<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Mcp;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Mcp\ZitadelClientInfo;

final class ZitadelClientInfoTest extends TestCase
{
    public function testNeedsARedirectAddress(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelClientInfo('App', []);
    }
}
