<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Credential;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Credential\ZitadelTokenRequest;

final class ZitadelTokenRequestTest extends TestCase
{
    public function testAddsFieldsToACopy(): void
    {
        $first = new ZitadelTokenRequest(new \Uri\Rfc3986\Uri('https://z.example.com/token'), ['a' => '1']);
        $second = $first->withParameter('b', '2')->withHeader('X-One', 'y');

        self::assertSame(['a' => '1'], $first->parameters);
        self::assertSame([], $first->headers);
        self::assertSame(['a' => '1', 'b' => '2'], $second->parameters);
        self::assertSame(['X-One' => 'y'], $second->headers);
    }

    public function testDumpsNoValues(): void
    {
        $request = new ZitadelTokenRequest(new \Uri\Rfc3986\Uri('https://z.example.com/token'), ['code' => 'zzz-code']);

        self::assertStringNotContainsString('zzz-code', print_r($request, true));
    }
}
