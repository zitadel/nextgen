<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Mcp;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Mcp\ZitadelCoazResource;

final class ZitadelCoazResourceTest extends TestCase
{
    public function testWritesTypeAndId(): void
    {
        self::assertSame(['type' => 't', 'id' => '$params.id'], new ZitadelCoazResource('t', '$params.id')->jsonSerialize());
    }
}
