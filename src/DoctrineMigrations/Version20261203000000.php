<?php

declare(strict_types=1);

namespace DoctrineMigrations;

use Doctrine\DBAL\Schema\Schema;
use Doctrine\DBAL\Schema\Table;
use Doctrine\Migrations\AbstractMigration;

final class Version20261203000000 extends AbstractMigration
{
    public function getDescription(): string
    {
        return 'Track progress of interactive course scans';
    }

    public function up(Schema $schema): void
    {
        $table = new Table('scan_progress');
        $table->addColumn('course_id', 'integer');
        $table->addColumn('status', 'string', ['length' => 20]);
        $table->addColumn('phase', 'string', ['length' => 20]);
        $table->addColumn('completed', 'integer');
        $table->addColumn('total', 'integer');
        $table->addColumn('updated_at', 'datetime');
        $table->setPrimaryKey(['course_id']);
        foreach ($this->connection->getDatabasePlatform()->getCreateTableSQL($table) as $sql) {
            $this->addSql($sql);
        }
    }

    public function down(Schema $schema): void
    {
        $this->addSql('DROP TABLE scan_progress');
    }
}
