<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Internal;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Internal\Json;

final class JsonTest extends TestCase
{
    public function testReadsOnlyObjects(): void
    {
        self::assertSame(['a' => ['b' => [1]]], Json::object('{"a":{"b":[1]}}'));
        self::assertNull(Json::object('[1]'));
        self::assertNull(Json::object('nope'));
        self::assertSame(['x'], Json::strings('x'));
        self::assertSame(['x'], Json::strings(['x', 1]));
        self::assertSame([], Json::strings(1));
        self::assertNull(Json::map('x'));
        self::assertSame('{"u":"a/b"}', Json::encode(['u' => 'a/b']));
    }
}
