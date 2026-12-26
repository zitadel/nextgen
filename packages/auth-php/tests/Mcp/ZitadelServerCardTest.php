<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Mcp;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Mcp\ZitadelServerCard;

final class ZitadelServerCardTest extends TestCase
{
    public function testKeepsItsValues(): void
    {
        self::assertSame('n', new ZitadelServerCard('n', '1', 'd')->name);
    }
}
