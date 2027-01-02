<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Types;

use PHPUnit\Framework\Attributes\TestWith;
use PHPUnit\Framework\TestCase;

/**
 * Runs PHPStan on the files of this folder, which mix types on purpose.
 */
final class TypesTest extends TestCase
{
    #[TestWith(['AccessTokenIsNotIdToken'])]
    #[TestWith(['UserIdIsNotClientId'])]
    public function testPhpStanRefusesTheMix(string $file): void
    {
        $command = [
            PHP_BINARY,
            __DIR__ . '/../../vendor/bin/phpstan',
            'analyse',
            '--configuration=' . __DIR__ . '/phpstan.neon',
            '--error-format=json',
            '--no-progress',
            '--memory-limit=1G',
            __DIR__ . '/' . $file . '.php',
        ];
        $process = proc_open($command, [1 => ['pipe', 'w'], 2 => ['pipe', 'w']], $pipes);
        self::assertIsResource($process);
        $output = (string) stream_get_contents($pipes[1]);
        proc_close($process);

        self::assertStringContainsString('"identifier":"argument.type"', $output);
    }
}
