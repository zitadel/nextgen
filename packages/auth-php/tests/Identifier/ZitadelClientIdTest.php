<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Identifier;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Identifier\ZitadelClientId;

final class ZitadelClientIdTest extends TestCase
{
    public function testKeepsItsText(): void
    {
        self::assertSame('abc-1', (string) new ZitadelClientId('abc-1'));
        self::assertSame('abc-1', new ZitadelClientId('abc-1')->value);
    }

    public function testRefusesAnEmptyValue(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelClientId('');
    }
}
