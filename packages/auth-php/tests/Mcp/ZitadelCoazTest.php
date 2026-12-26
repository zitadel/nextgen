<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Mcp;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Mcp\ZitadelCoaz;
use Zitadel\Auth\Mcp\ZitadelCoazEvaluation;
use Zitadel\Auth\Mcp\ZitadelCoazResource;

final class ZitadelCoazTest extends TestCase
{
    public function testNamesTheCallerAsSubject(): void
    {
        $mapping = new ZitadelCoaz(new ZitadelCoazEvaluation('can', new ZitadelCoazResource('t', '1')))->jsonSerialize();

        self::assertSame(
            ['evaluation' => [
                'subject' => ['type' => 'identity', 'id' => '$token.sub'],
                'action' => ['name' => 'can'],
                'resource' => ['type' => 't', 'id' => '1'],
            ]],
            $mapping,
        );
    }
}
