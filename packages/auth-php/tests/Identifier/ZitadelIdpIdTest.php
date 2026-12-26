<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Identifier;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Identifier\ZitadelIdpId;

final class ZitadelIdpIdTest extends TestCase
{
    public function testKeepsItsValueAndRefusesAnEmptyOne(): void
    {
        self::assertSame('idp', (string) new ZitadelIdpId('idp'));
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelIdpId('');
    }
}
