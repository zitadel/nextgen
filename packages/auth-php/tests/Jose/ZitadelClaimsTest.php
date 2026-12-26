<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Jose;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Jose\ZitadelClaims;

final class ZitadelClaimsTest extends TestCase
{
    public function testReadsAWrongTypeAsMissing(): void
    {
        $claims = new ZitadelClaims(['s' => 'x', 'n' => 5, 'e' => '', 'm' => ['k' => 1], 'l' => ['a']]);

        self::assertSame('x', $claims->string('s'));
        self::assertNull($claims->string('n'));
        self::assertNull($claims->string('e'));
        self::assertSame(5, $claims->time('n'));
        self::assertNull($claims->time('s'));
        self::assertSame(['k' => 1], $claims->map('m'));
        self::assertNull($claims->map('s'));
        self::assertSame(['a'], $claims->strings('l'));
        self::assertNull($claims->get('nope'));
        self::assertCount(5, $claims->all());
    }
}
