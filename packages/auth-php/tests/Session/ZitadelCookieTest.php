<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Session;

use Nyholm\Psr7\Response;
use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Session\ZitadelCookie;

final class ZitadelCookieTest extends TestCase
{
    public function testWritesSafeAttributes(): void
    {
        $response = ZitadelCookie::apply([new ZitadelCookie('__Host-a', 'v', 60), new ZitadelCookie('b', '', -1, false)], new Response());

        self::assertSame(
            ['__Host-a=v; Path=/; Max-Age=60; HttpOnly; Secure; SameSite=Lax', 'b=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax'],
            $response->getHeader('Set-Cookie'),
        );
        self::assertSame('v', ZitadelCookie::read(new ServerRequest('GET', '/')->withCookieParams(['a' => 'v']), 'a'));
        self::assertNull(ZitadelCookie::read(new ServerRequest('GET', '/'), 'a'));
    }
}
