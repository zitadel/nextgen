<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Proxy;

use Nyholm\Psr7\Response;
use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Proxy\ZitadelProxyHeaders;

final class ZitadelProxyHeadersTest extends TestCase
{
    public function testRenamesTheSessionCookieBothWays(): void
    {
        $headers = new ZitadelProxyHeaders('__Host-zitadel_session_p', new \Uri\Rfc3986\Uri('https://app.test'), '/__nextgen');
        $from = new ServerRequest('GET', 'https://app.test/', [
            'Cookie' => '__Host-zitadel_session_p=a; __Host-zitadel_session_q=b; __Host-zitadel-session=c; theme=d',
            'Authorization' => 'Bearer x',
            'X-Zitadel-Admin' => '1',
        ]);

        $sent = $headers->request($from, new ServerRequest('GET', 'https://login.test/'));
        self::assertSame('__Host-zitadel_session=a; theme=d', $sent->getHeaderLine('Cookie'));
        self::assertFalse($sent->hasHeader('Authorization'));
        self::assertFalse($sent->hasHeader('X-Zitadel-Admin'));

        $answer = $headers->response(new Response(302, [
            'Set-Cookie' => '__Host-zitadel_session=n; Domain=login.test; Max-Age=5',
            'Location' => 'https://evil.test//x?y=1',
        ]), '/api/v1/a');
        self::assertSame('__Host-zitadel_session_p=n; Path=/; Max-Age=5; HttpOnly; Secure; SameSite=Lax', $answer->getHeaderLine('Set-Cookie'));
        self::assertSame('/x?y=1', $answer->getHeaderLine('Location'));
    }
}
