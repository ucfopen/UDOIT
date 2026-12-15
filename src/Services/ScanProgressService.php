<?php

namespace App\Services;

use Doctrine\DBAL\Connection;
use Doctrine\DBAL\Exception\UniqueConstraintViolationException;
use Doctrine\DBAL\Platforms\AbstractMySQLPlatform;
use Doctrine\DBAL\Platforms\PostgreSQLPlatform;

/**
 * Progress is written separately from Doctrine's unit of work so polling
 * requests can see it while a scan is running.
 */
class ScanProgressService
{
    // PostgreSQL advisory-lock namespace for course scans ("UDOI" in ASCII)
    // The course ID is the second key, making locks for different courses different from each other.
    private const POSTGRES_SCAN_LOCK_NAMESPACE = 0x55444F49;

    public function __construct(private Connection $connection) {}

    public function start(int $courseId): bool
    {
        $platform = $this->connection->getDatabasePlatform();
        $usesAdvisoryLock = $platform instanceof AbstractMySQLPlatform || $platform instanceof PostgreSQLPlatform;
        if ($usesAdvisoryLock && !$this->acquireLock($courseId)) {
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
                // A connection-scoped lock allows recovery of a stale row
                // left by a worker that lost its database connection
                $condition = $usesAdvisoryLock ? '' : " AND status <> 'running'";
                $updated = $this->connection->executeStatement(
                    "UPDATE scan_progress SET status = 'running', phase = 'fetching', completed = 0, total = 0, updated_at = ? WHERE course_id = ?" . $condition,
                    [gmdate('Y-m-d H:i:s'), $courseId]
                );
                return $usesAdvisoryLock || $updated === 1;
            }
        } catch (\Throwable $e) {
            if ($usesAdvisoryLock) {
                $this->releaseLock($courseId);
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
            $this->releaseLock($courseId);
        }
    }

    public function get(int $courseId): array
    {
        return $this->connection->fetchAssociative(
            'SELECT status, phase, completed, total, updated_at FROM scan_progress WHERE course_id = ?',
            [$courseId]
        ) ?: ['status' => 'idle'];
    }

    /** Returns null on platforms without connection-scoped scan locks. */
    public function isActive(int $courseId): ?bool
    {
        $platform = $this->connection->getDatabasePlatform();
        if ($platform instanceof AbstractMySQLPlatform) {
            return $this->connection->fetchOne('SELECT IS_USED_LOCK(?)', [$this->lockName($courseId)]) !== null;
        }
        if ($platform instanceof PostgreSQLPlatform) {
            $result = $this->connection->fetchOne(
                "SELECT EXISTS (SELECT 1 FROM pg_locks WHERE locktype = 'advisory' AND database = (SELECT oid FROM pg_database WHERE datname = current_database()) AND classid = CAST(? AS oid) AND objid = CAST(? AS oid) AND objsubid = 2 AND granted)",
                [self::POSTGRES_SCAN_LOCK_NAMESPACE, $courseId]
            );
            return $result === true || $result === 1 || $result === '1' || $result === 't';
        }
        return null;
    }

    private function lockName(int $courseId): string
    {
        return 'udoit_scan_' . substr(hash('sha256', $this->connection->getDatabase() . ':' . $courseId), 0, 48);
    }

    private function acquireLock(int $courseId): bool
    {
        if ($this->connection->getDatabasePlatform() instanceof PostgreSQLPlatform) {
            $result = $this->connection->fetchOne(
                'SELECT pg_try_advisory_lock(CAST(? AS integer), CAST(? AS integer))',
                [self::POSTGRES_SCAN_LOCK_NAMESPACE, $courseId]
            );
            return $result === true || $result === 1 || $result === '1' || $result === 't';
        }

        return (int) $this->connection->fetchOne('SELECT GET_LOCK(?, 0)', [$this->lockName($courseId)]) === 1;
    }

    private function releaseLock(int $courseId): void
    {
        $platform = $this->connection->getDatabasePlatform();
        if ($platform instanceof PostgreSQLPlatform) {
            $this->connection->fetchOne(
                'SELECT pg_advisory_unlock(CAST(? AS integer), CAST(? AS integer))',
                [self::POSTGRES_SCAN_LOCK_NAMESPACE, $courseId]
            );
        } elseif ($platform instanceof AbstractMySQLPlatform) {
            $this->connection->fetchOne('SELECT RELEASE_LOCK(?)', [$this->lockName($courseId)]);
        }
    }
}
