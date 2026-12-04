<?php

namespace App\Services;

use Doctrine\DBAL\Connection;
use Doctrine\DBAL\Exception\UniqueConstraintViolationException;
use Doctrine\DBAL\Platforms\AbstractMySQLPlatform;

/**
 * Progress is written separately from Doctrine's unit of work so polling
 * requests can see it while a scan is running.
 */
class ScanProgressService
{
    public function __construct(private Connection $connection) {}

    public function start(int $courseId): bool
    {
        $mysqlLock = $this->connection->getDatabasePlatform() instanceof AbstractMySQLPlatform;
        if ($mysqlLock && (int) $this->connection->fetchOne(
            'SELECT GET_LOCK(?, 0)',
            [$this->lockName($courseId)]
        ) !== 1) {
            return false;
        }

        try {
            try {
                $this->connection->insert('scan_progress', [
                    'course_id' => $courseId, 'status' => 'running', 'phase' => 'fetching',
                    'completed' => 0, 'total' => 0, 'updated_at' => gmdate('Y-m-d H:i:s'),
                ]);
                return true;
            } catch (UniqueConstraintViolationException $e) {
                // The connection-scoped MySQL lock proves no other tracked
                // scan is running, even if a crashed worker left a stale row.
                $condition = $mysqlLock ? '' : " AND status <> 'running'";
                $updated = $this->connection->executeStatement(
                    "UPDATE scan_progress SET status = 'running', phase = 'fetching', completed = 0, total = 0, updated_at = ? WHERE course_id = ?" . $condition,
                    [gmdate('Y-m-d H:i:s'), $courseId]
                );
                return $mysqlLock || $updated === 1;
            }
        } catch (\Throwable $e) {
            if ($mysqlLock) {
                $this->connection->fetchOne('SELECT RELEASE_LOCK(?)', [$this->lockName($courseId)]);
            }
            throw $e;
        }
    }

    public function update(int $courseId, string $phase, int $completed = 0, int $total = 0): void
    {
        $this->connection->update('scan_progress', [
            'phase' => $phase, 'completed' => $completed, 'total' => $total,
            'updated_at' => gmdate('Y-m-d H:i:s'),
        ], ['course_id' => $courseId]);
    }

    public function finish(int $courseId, string $status): void
    {
        try {
            $this->connection->update('scan_progress', [
                'status' => $status, 'updated_at' => gmdate('Y-m-d H:i:s'),
            ], ['course_id' => $courseId]);
        } finally {
            if ($this->connection->getDatabasePlatform() instanceof AbstractMySQLPlatform) {
                $this->connection->fetchOne('SELECT RELEASE_LOCK(?)', [$this->lockName($courseId)]);
            }
        }
    }

    public function get(int $courseId): array
    {
        return $this->connection->fetchAssociative(
            'SELECT status, phase, completed, total, updated_at FROM scan_progress WHERE course_id = ?',
            [$courseId]
        ) ?: ['status' => 'idle'];
    }

    private function lockName(int $courseId): string
    {
        return 'udoit_scan_' . substr(hash('sha256', $this->connection->getDatabase() . ':' . $courseId), 0, 48);
    }
}
