<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Proxy;

use Nyholm\Psr7\Response;
use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\Attributes\TestWith;
use Psr\Http\Message\RequestInterface;
use Psr\Http\Message\ResponseInterface;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Proxy\ZitadelProxyHeaders;
use Zitadel\Auth\Tests\AuthTestCase;
use Zitadel\Auth\Tests\HostedFixture;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

final class ProxyTest extends AuthTestCase
{
    use HostedFixture;
    private const array PROXY_PATHS = [
        'forwarded' => [
            '/__nextgen/api/v1/projects/abc/sessions/me',
            '/__nextgen/idp/google/callback',
            '/__nextgen/oauth/abc',
            '/__nextgen/oauth/abc/token',
            '/__nextgen/oauth/abc/.well-known/openid-configuration',
            '/__nextgen/.well-known/oauth-authorization-server/oauth/abc',
            '/__nextgen/.well-known/openid-configuration/oauth/abc',
            '/.well-known/oauth-authorization-server/__nextgen/oauth/abc',
        ],
        'refused' => [
            '/__nextgen/oauth',
            '/__nextgen/oauth/abcd',
            '/__nextgen/oauth/abcd/token',
            '/__nextgen/oauth/ab',
            '/__nextgen/.well-known/oauth-authorization-server/oauth/abcd',
            '/__nextgen/.well-known/openid-configuration/oauth/abcd',
            '/__nextgen/.well-known/oauth-authorization-server/oauth',
            '/.well-known/oauth-authorization-server/__nextgen/oauth/abcd',
            '/.well-known/oauth-authorization-server/__nextgen/oauth/abc/x',
            '/.well-known/oauth-authorization-server/__nextgen/oauth',
            '/__nextgen/%6Fauth/abc/token',
            '/__nextgen/oauth/abc/../abcd/token',
            '/__nextgen/oauth/abc%2F..%2Fabcd',
            '/__nextgen/admin',
            '/other',
            '/__nextgen',
            '/__nextgen/api%2fv1/x',
        ],
    ];

    private const array FORWARDED_FOR = [
        [
            'name' => 'not trusted',
            'trust' => false,
            'peer' => '192.0.2.1',
            'sent' => '203.0.113.9',
            'forwarded' => '192.0.2.1',
        ],
        [
            'name' => 'trusted',
            'trust' => true,
            'peer' => '192.0.2.1',
            'sent' => '203.0.113.9',
            'forwarded' => '203.0.113.9, 192.0.2.1',
        ],
        [
            'name' => 'trusted without a chain',
            'trust' => true,
            'peer' => '192.0.2.1',
            'sent' => '',
            'forwarded' => '192.0.2.1',
        ],
    ];

    private const string EXCHANGE = '/__nextgen/api/v1/projects/abc/sessions/exchange';
    private const string PROBE = '/__nextgen/api/v1/projects/abc/sessions/me';
    private const string ISSUED = '__Host-zitadel_session=new; Path=/; Domain=id.example.com';

    public function testTheExchangeGetsTheSecretOfTheProject(): void
    {
        foreach ([['Sec-Fetch-Site' => 'same-origin'], ['Origin' => 'https://app.example.com'], []] as $headers) {
            $this->pass('POST', self::EXCHANGE, headers: $headers);
            self::assertSame('Bearer project-secret', $this->sent()->getHeaderLine('Authorization'));
            self::assertSame('/api/v1/projects/abc/sessions/exchange', $this->sent()->getUri()->getPath());
        }
    }

    public function testAnOriginWithTheDefaultPortGetsTheSecret(): void
    {
        $this->pass('POST', self::EXCHANGE, headers: ['Origin' => 'https://app.example.com:443']);

        self::assertSame('Bearer project-secret', $this->sent()->getHeaderLine('Authorization'));
    }

    #[TestWith(['203.0.113.7', '203.0.113.7'], 'the given address')]
    #[TestWith([null, '192.0.2.1'], 'no address')]
    public function testTheClientAddressGoesUp(?string $given, string $expected): void
    {
        $options = new ZitadelAuthOptions(clock: $this->clock, clientAddress: static fn(): ?string => $given);
        $auth = new ZitadelAuth($this->hostedConfig(), $this->transportHttp(), $this->cache, $options);

        $auth->routes()->handle($this->browse('GET', '/__nextgen/api/v1/x'));

        self::assertSame($expected, $this->sent()->getHeaderLine('X-Forwarded-For'));
    }

    public function testOtherCallsDoNotGetTheSecret(): void
    {
        foreach ([
            ['POST', self::EXCHANGE, ['Sec-Fetch-Site' => 'cross-site']],
            ['POST', self::EXCHANGE, ['Sec-Fetch-Site' => 'same-site', 'Origin' => 'https://app.example.com']],
            ['POST', self::EXCHANGE, ['Origin' => 'https://evil.example.com']],
            ['GET', self::EXCHANGE, []],
            ['POST', '/__nextgen/api/v1/projects/abcd/sessions/exchange', []],
            ['POST', self::PROBE, []],
        ] as [$method, $target, $headers]) {
            $this->pass($method, $target, headers: $headers);
            self::assertSame('', $this->sent()->getHeaderLine('Authorization'), $method . ' ' . $target);
        }
    }

    public function testTheAuthorizationOfTheCallerPasses(): void
    {
        $this->pass('POST', self::EXCHANGE, headers: ['Authorization' => 'Bearer mine', 'Sec-Fetch-Site' => 'same-origin']);

        self::assertSame('Bearer mine', $this->sent()->getHeaderLine('Authorization'));
    }

    public function testTheAuthorizationOfTheCallerPassesOnTheTokenPath(): void
    {
        $this->pass('POST', '/__nextgen/oauth/abc/token', headers: ['Authorization' => 'Bearer mine', 'Proxy-Authorization' => 'Basic eA==']);

        self::assertSame('Bearer mine', $this->sent()->getHeaderLine('Authorization'));
        self::assertFalse($this->sent()->hasHeader('Proxy-Authorization'));
    }

    public function testOnlyTheOwnSessionCookieGoesUp(): void
    {
        $this->pass('POST', self::EXCHANGE, [
            self::OWN => 'tok', self::SHARED => 'planted', '__Host-zitadel-session' => 'lib', '__Host-zitadel_session_q' => 'b', 'app' => '1', '__Host-_zsso' => 's',
        ], ['Connection' => 'X-Foo', 'X-Foo' => 'hop', 'X-Zitadel-Admin' => '1', 'X-Zitadel-CSRF' => 'c']);

        self::assertSame('__Host-_zsso=s; __Host-zitadel_session=tok', $this->sent()->getHeaderLine('Cookie'));
        self::assertFalse($this->sent()->hasHeader('X-Foo'));
        self::assertFalse($this->sent()->hasHeader('X-Zitadel-Admin'));
        self::assertSame('c', $this->sent()->getHeaderLine('X-Zitadel-CSRF'));
    }

    public function testTheSharedCookieGoesUpWithTheSessionProbeOnly(): void
    {
        $this->pass('GET', self::PROBE, [self::SHARED => 'live']);
        self::assertSame(self::SHARED . '=live', $this->sent()->getHeaderLine('Cookie'));
        $this->pass('GET', '/__nextgen/api/v1/projects/abc/users/me', [self::SHARED => 'live']);
        self::assertSame('', $this->sent()->getHeaderLine('Cookie'));
        $this->pass('GET', self::PROBE, [self::SHARED => 'live', self::OWN => 'own']);
        self::assertSame(self::SHARED . '=own', $this->sent()->getHeaderLine('Cookie'));
    }

    public function testAProbedSharedSessionIsCopied(): void
    {
        $response = $this->pass('GET', self::PROBE, [self::SHARED => 'live']);

        self::assertSame([self::OWN . '=live; Path=/; HttpOnly; SameSite=Lax; Secure'], $response->getHeader('Set-Cookie'));
        self::assertSame('private, no-store', $response->getHeaderLine('Cache-Control'));
        self::assertStringContainsString('"user_id":"ada"', (string) $response->getBody());
        self::assertSame([], $this->pass('GET', self::PROBE, [self::SHARED => 'other'])->getHeader('Set-Cookie'));
    }

    public function testAProbeAnswerThatIsTooLargeIsNotKept(): void
    {
        $this->override = static fn(): Response => new Response(200, [], str_repeat('x', 1_048_577));

        $response = $this->pass('GET', self::PROBE, [self::SHARED => 'live']);

        self::assertSame(502, $response->getStatusCode());
        self::assertSame([], $response->getHeader('Set-Cookie'));
    }

    public function testSigningInOrOutRetiresTheSharedSession(): void
    {
        $cleared = self::SHARED . '=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure';
        $this->override = static fn(RequestInterface $r): ?ResponseInterface => str_ends_with($r->getUri()->getPath(), '/exchange')
            ? new Response(200, ['Set-Cookie' => self::ISSUED]) : null;
        $in = $this->pass('POST', self::EXCHANGE, [self::SHARED => 'live']);
        self::assertContains($cleared, $in->getHeader('Set-Cookie'));
        self::assertNotContains('DELETE', array_map(static fn(RequestInterface $r): string => $r->getMethod(), $this->server()->requests));
        $out = $this->pass('DELETE', self::PROBE, [self::OWN => 'x', self::SHARED => 'live']);
        self::assertContains($cleared, $out->getHeader('Set-Cookie'));
        self::assertSame('DELETE', $this->sent()->getMethod());
        self::assertSame(self::SHARED . '=live', $this->sent()->getHeaderLine('Cookie'));
    }

    public function testTheCookieOfTheServerBecomesTheOneOfTheApplication(): void
    {
        $this->override = static fn(): ResponseInterface => new Response(200, [
            'Set-Cookie' => [self::ISSUED . '; Max-Age=5', 'zitadel_session_other=x'],
        ]);
        $response = $this->pass('POST', self::EXCHANGE);

        self::assertSame([self::OWN . '=new; Path=/; Max-Age=5; HttpOnly; SameSite=Lax; Secure'], $response->getHeader('Set-Cookie'));
        self::assertSame('private, no-store', $response->getHeaderLine('Cache-Control'));
        $this->override = static fn(): ResponseInterface => new Response(200, ['Set-Cookie' => self::ISSUED . '; Domain=x.test; Partitioned']);
        self::assertSame(
            [self::OWN . '=new; Path=/; Partitioned; HttpOnly; SameSite=Lax; Secure'],
            $this->pass('POST', self::EXCHANGE)->getHeader('Set-Cookie'),
        );
        // The path is matched as the server reads it, so an escaped letter changes nothing.
        self::assertSame(200, $this->pass('GET', '/__nextgen/%61pi/v1/x')->getStatusCode());
    }

    public function testAnAnswerWithoutACookieKeepsItsCacheControl(): void
    {
        $this->override = static fn(): ResponseInterface => new Response(200, ['Cache-Control' => 'max-age=60', 'Set-Cookie' => 'theme=dark']);
        $response = $this->pass('GET', '/__nextgen/api/v1/x');

        self::assertSame('max-age=60', $response->getHeaderLine('Cache-Control'));
        self::assertSame(['theme=dark'], $response->getHeader('Set-Cookie'));
    }

    public function testARedirectStaysOnTheApplication(): void
    {
        foreach ([
            'https://evil.example.com//x?a=1' => '/x?a=1',
            'next?flow=1' => '/__nextgen/idp/google/next?flow=1',
            'javascript:alert(1)' => '',
            '' => '',
        ] as $to => $want) {
            $this->override = static fn(): ResponseInterface => new Response(302, ['Location' => $to]);
            self::assertSame($want, $this->pass('GET', '/__nextgen/idp/google/callback')->getHeaderLine('Location'), $to);
        }
    }

    public function testTheServerIsToldHowItWasReached(): void
    {
        $this->pass('GET', '/__nextgen/api/v1/x', headers: ['X-Forwarded-Host' => 'evil.example', 'Forwarded' => 'host=evil'], config: $this->hostedConfig('/sign-in?lang=de'));

        self::assertSame('/__nextgen', $this->sent()->getHeaderLine('X-Forwarded-Prefix'));
        self::assertSame('app.example.com', $this->sent()->getHeaderLine('X-Forwarded-Host'));
        self::assertSame('https', $this->sent()->getHeaderLine('X-Forwarded-Proto'));
        self::assertSame('/sign-in', $this->sent()->getHeaderLine('X-Zitadel-Login-Path'));
        self::assertFalse($this->sent()->hasHeader('Forwarded'));
    }

    public function testTheLoginPathIsSlashLoginByDefault(): void
    {
        $this->pass('GET', '/__nextgen/api/v1/x');

        self::assertSame('/login', $this->sent()->getHeaderLine('X-Zitadel-Login-Path'));
    }

    public function testWithoutAFixedAddressTheRequestNamesIt(): void
    {
        $this->pass('GET', 'http://localhost:3000/__nextgen/api/v1/x');

        self::assertSame('localhost:3000', $this->sent()->getHeaderLine('X-Forwarded-Host'));
        self::assertSame('http', $this->sent()->getHeaderLine('X-Forwarded-Proto'));
    }

    #[TestWith(['app.internal', 'http', false], 'not trusted')]
    #[TestWith(['app.example.com', 'https', true], 'trusted')]
    public function testReadsTheForwardedHeadersOnlyWhenTrusted(string $host, string $proto, bool $trust): void
    {
        $this->pass('GET', 'http://app.internal/__nextgen/api/v1/x', headers: ['X-Forwarded-Host' => 'app.example.com', 'X-Forwarded-Proto' => 'https'], config: $this->hostedConfig(trust: $trust));

        self::assertSame([$host, $proto], [$this->sent()->getHeaderLine('X-Forwarded-Host'), $this->sent()->getHeaderLine('X-Forwarded-Proto')]);
    }

    public function testALargeBodyIsRefusedBeforeItIsSent(): void
    {
        $request = new ServerRequest('POST', 'https://app.example.com/__nextgen/api/v1/x', [], str_repeat('x', (1 << 20) + 1));

        self::assertSame(413, $this->hostedAuth()->routes()->handle($request)->getStatusCode());
        self::assertCount(0, $this->server()->requests);
    }

    public function testARedirectOfTheHeadersAloneIsMoved(): void
    {
        $headers = new ZitadelProxyHeaders(self::OWN, new \Uri\Rfc3986\Uri('https://a.example'), '/__nextgen');

        $moved = $headers->response(new Response(302, ['Location' => 'https://evil.example/ui/login?a=1']), '/__nextgen/api/v1/x');

        self::assertSame('/ui/login?a=1', $moved->getHeaderLine('Location'));
    }

    /** @param array<string, mixed> $case */
    #[DataProvider('forwardedForCases')]
    public function testForwardedForVectors(array $case): void
    {
        $sent = is_string($case['sent']) ? $case['sent'] : throw new \RuntimeException('The sent address is not a string');
        $this->pass('GET', '/__nextgen/api/v1/x', headers: $sent === '' ? [] : ['X-Forwarded-For' => $sent], config: $this->hostedConfig(trust: $case['trust'] === true));

        self::assertSame($case['forwarded'], $this->sent()->getHeaderLine('X-Forwarded-For'));
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function forwardedForCases(): iterable
    {
        foreach (self::FORWARDED_FOR as $case) {
            yield $case['name'] => [$case];
        }
    }

    public function testProxyPathVectors(): void
    {
        foreach (self::PROXY_PATHS['forwarded'] as $path) {
            $before = count($this->server()->requests);
            $this->pass('GET', $path);
            self::assertCount($before + 1, $this->server()->requests, $path);
        }
        foreach (self::PROXY_PATHS['refused'] as $path) {
            $before = count($this->server()->requests);
            self::assertSame(404, $this->pass('GET', $path)->getStatusCode(), $path);
            self::assertCount($before, $this->server()->requests, $path);
        }
    }

    public function testTheMetadataOutsideTheReservedPathIsAsked(): void
    {
        $this->pass('GET', '/.well-known/oauth-authorization-server/__nextgen/oauth/abc');

        self::assertSame('/.well-known/oauth-authorization-server/oauth/abc', $this->sent()->getUri()->getPath());
    }

    public function testAnotherIssuerIsRefusedLikeTheServerRefusesIt(): void
    {
        $response = $this->pass('GET', '/__nextgen/oauth/abcd/token');

        self::assertSame(404, $response->getStatusCode());
        self::assertSame('application/json', $response->getHeaderLine('Content-Type'));
        self::assertSame('no-store', $response->getHeaderLine('Cache-Control'));
        self::assertSame('{"error":"invalid_request","error_description":"no authorization server at this issuer"}', (string) $response->getBody());
    }

    public function testASlowServerIsCutOff(): void
    {
        // The PSR-18 client holds the time limit and fails the call.
        $this->server()->failNext(1);

        self::assertSame(502, $this->pass('GET', '/__nextgen/api/v1/x')->getStatusCode());
    }

    /**
     * @param array<string, string> $cookies
     * @param array<string, string> $headers
     */
    private function pass(string $method, string $target, array $cookies = [], array $headers = [], ?ZitadelAuthConfig $config = null): ResponseInterface
    {
        return $this->hostedAuth($config)->routes()->handle($this->browse($method, $target, $cookies, $headers));
    }
}
