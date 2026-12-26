<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Identifier;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Identifier\ZitadelProjectId;

final class ZitadelProjectIdTest extends TestCase
{
    public function testKeepsItsText(): void
    {
        self::assertSame('abc-1', (string) new ZitadelProjectId('abc-1'));
        self::assertSame('abc-1', new ZitadelProjectId('abc-1')->value);
    }

    public function testRefusesAnEmptyValue(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelProjectId('');
    }
}
