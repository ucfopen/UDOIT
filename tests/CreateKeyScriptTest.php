<?php

use PHPUnit\Framework\TestCase;
use Symfony\Component\Process\Process;

final class CreateKeyScriptTest extends TestCase
{
    public function testUpdatesExistingKeyOrAppendsMissingKey(): void
    {
        $cases = [
            ["DATABASE_ENCODE_KEY=\"existingValue\" # Generated with a script\nOTHER=value\n", "DATABASE_ENCODE_KEY=\"KEY\" # Generated with a script\nOTHER=value\n"],
            ["DATABASE_ENCODE_KEY=\"old#value\"\r\n", "DATABASE_ENCODE_KEY=\"KEY\"\r\n"],
            ["DATABASE_ENCODE_KEY=\"old\\\" # value\" # comment\n", "DATABASE_ENCODE_KEY=\"KEY\" # comment\n"],
            ["DATABASE_ENCODE_KEY='old#value' # comment\n", "DATABASE_ENCODE_KEY=\"KEY\" # comment\n"],
            ["DATABASE_ENCODE_KEY=old # comment\n", "DATABASE_ENCODE_KEY=\"KEY\" # comment\n"],
            ["DATABASE_ENCODE_KEY=old#value\n", "DATABASE_ENCODE_KEY=\"KEY\"\n"],
            ["# DATABASE_ENCODE_KEY=\"old\"\nOTHER=value\n", "# DATABASE_ENCODE_KEY=\"old\"\nOTHER=value\n\nDATABASE_ENCODE_KEY=\"KEY\"\n"],
        ];

        foreach ($cases as [$input, $expected]) {
            $envFile = tempnam(sys_get_temp_dir(), 'udoit-env-');
            self::assertNotFalse($envFile);

            try {
                file_put_contents($envFile, $input);
                $process = new Process([PHP_BINARY, dirname(__DIR__).'/scripts/create-key.php', $envFile]);
                $process->setInput("y\n");
                $process->mustRun();

                $actual = file_get_contents($envFile);
                self::assertIsString($actual);
                $actual = preg_replace('/^DATABASE_ENCODE_KEY="[A-Za-z0-9+\/=]+"(?=[ \t#\r\n]|$)/m', 'DATABASE_ENCODE_KEY="KEY"', $actual, -1, $count);
                self::assertSame(1, $count);
                self::assertSame($expected, $actual);
            } finally {
                unlink($envFile);
            }
        }
    }
}
