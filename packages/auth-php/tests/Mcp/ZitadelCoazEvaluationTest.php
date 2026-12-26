<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Mcp;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Mcp\ZitadelCoazEvaluation;
use Zitadel\Auth\Mcp\ZitadelCoazResource;

final class ZitadelCoazEvaluationTest extends TestCase
{
    public function testKeepsTheContext(): void
    {
        $evaluation = new ZitadelCoazEvaluation('a', new ZitadelCoazResource('t', '1'), ['k' => 'v']);

        self::assertSame(['k' => 'v'], $evaluation->jsonSerialize()['context'] ?? null);
    }
}
