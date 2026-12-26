<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Mcp;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Credential\ZitadelPublicCredential;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Mcp\ZitadelRegisteredClient;

final class ZitadelRegisteredClientTest extends TestCase
{
    public function testKeepsIdAndCredential(): void
    {
        $id = new ZitadelClientId('c');

        self::assertSame($id, new ZitadelRegisteredClient($id, new ZitadelPublicCredential($id))->clientId);
    }
}
