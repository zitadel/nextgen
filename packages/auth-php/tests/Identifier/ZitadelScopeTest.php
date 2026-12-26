<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Identifier;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Identifier\ZitadelScope;

final class ZitadelScopeTest extends TestCase
{
    public function testKeepsItsText(): void
    {
        self::assertSame('abc-1', (string) new ZitadelScope('abc-1'));
        self::assertSame('abc-1', new ZitadelScope('abc-1')->value);
    }

    public function testRefusesAnEmptyValue(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelScope('');
    }

    public function testRefusesAScopeWithASpace(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelScope('read write');
    }
}
