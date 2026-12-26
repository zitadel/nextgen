<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Login;

use Nyholm\Psr7\Factory\Psr17Factory;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Login\ZitadelRedirect;
use Zitadel\Auth\Session\ZitadelCookie;

final class ZitadelRedirectTest extends TestCase
{
    public function testBecomesA302WithCookies(): void
    {
        $response = new ZitadelRedirect(new \Uri\Rfc3986\Uri('/x'), [new ZitadelCookie('a', 'b', 1)])->toResponse(new Psr17Factory());

        self::assertSame(302, $response->getStatusCode());
        self::assertSame('/x', $response->getHeaderLine('Location'));
        self::assertNotSame('', $response->getHeaderLine('Set-Cookie'));
    }
}
