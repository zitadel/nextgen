<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel\Tests;

use GuzzleHttp\Psr7\Response as PsrResponse;
use Illuminate\Http\Request;
use PHPUnit\Framework\TestCase;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\MiddlewareInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Symfony\Component\HttpFoundation\Cookie;
use Symfony\Component\HttpFoundation\Response;
use Symfony\Component\HttpFoundation\StreamedResponse;
use Zitadel\Auth\Laravel\ZitadelRequestAdapter;
use Zitadel\Auth\Session\ZitadelSessions;
use Zitadel\Auth\Session\ZitadelUserSession;

final class ZitadelRequestAdapterTest extends TestCase
{
    public function testKeepsTheAddressHeadersAndCookiesWithoutTheBody(): void
    {
        $request = Request::create(
            'https://app.example.com/orders?b=2&a=1',
            'POST',
            cookies: ['__Host-zitadel-session' => 'sealed'],
            server: ['HTTP_AUTHORIZATION' => 'Bearer t'],
            content: 'body',
        );
        $request->attributes->set(ZitadelUserSession::class, 'earlier');

        $psr = new ZitadelRequestAdapter()->toPsr($request);

        self::assertSame('POST', $psr->getMethod());
        self::assertSame('https://app.example.com/orders?b=2&a=1', (string) $psr->getUri());
        self::assertSame('Bearer t', $psr->getHeaderLine('Authorization'));
        self::assertSame(['__Host-zitadel-session' => 'sealed'], $psr->getCookieParams());
        self::assertSame(['b' => '2', 'a' => '1'], $psr->getQueryParams());
        self::assertSame('earlier', $psr->getAttribute(ZitadelUserSession::class));
        self::assertSame('', (string) $psr->getBody());
    }

    public function testGivesTheBodyToTheRoutesThatReadIt(): void
    {
        $request = Request::create('https://app.example.com/auth/backchannel-logout', 'POST', ['logout_token' => 'x']);

        $psr = new ZitadelRequestAdapter()->toPsrWithBody($request);

        self::assertSame(['logout_token' => 'x'], $psr->getParsedBody());
    }

    public function testReadsTheRawBodyAsAStream(): void
    {
        $request = Request::create('https://app.example.com/orders', 'POST', content: '{"a":1}');

        self::assertSame('{"a":1}', (string) new ZitadelRequestAdapter()->toPsrWithBody($request)->getBody());
    }

    public function testKeepsTheCookiesOfAPsrResponseUnchanged(): void
    {
        $response = new ZitadelRequestAdapter()->toLaravel(new PsrResponse(302, [
            'Location' => '/next',
            'Set-Cookie' => ['__Host-zitadel-session.1=a-b_c; Path=/; Max-Age=60; HttpOnly; SameSite=Lax; Secure'],
        ]));

        $cookie = $response->headers->getCookies()[0];
        self::assertSame(302, $response->getStatusCode());
        self::assertSame(['__Host-zitadel-session.1', 'a-b_c'], [$cookie->getName(), $cookie->getValue()]);
        self::assertTrue($cookie->isSecure() && $cookie->isHttpOnly());
        self::assertSame('lax', $cookie->getSameSite());
    }

    public function testAddsTheHeadersOfTheMiddlewareToTheResponseOfLaravel(): void
    {
        $streamed = new StreamedResponse(static function (): void {});
        $streamed->headers->setCookie(Cookie::create('mine', 'application'));
        $middleware = self::middleware(static fn(ResponseInterface $response): ResponseInterface => $response
            ->withHeader('X-Extra', 'yes')
            ->withAddedHeader('Set-Cookie', 'mine=library; Path=/')
            ->withAddedHeader('Set-Cookie', 'other=library; Path=/'));

        $response = new ZitadelRequestAdapter()->through($middleware, Request::create('/'), static fn(): Response => $streamed);

        $cookies = [];
        foreach ($response->headers->getCookies() as $cookie) {
            $cookies[$cookie->getName()] = $cookie->getValue();
        }
        self::assertSame($streamed, $response);
        self::assertSame('yes', $response->headers->get('X-Extra'));
        self::assertSame(['mine' => 'application', 'other' => 'library'], $cookies);
    }

    public function testAnswersForAMiddlewareThatStopsTheRequest(): void
    {
        $middleware = new class implements MiddlewareInterface {
            #[\Override]
            public function process(ServerRequestInterface $request, RequestHandlerInterface $handler): ResponseInterface
            {
                return new PsrResponse(403);
            }
        };

        $response = new ZitadelRequestAdapter()->through(
            $middleware,
            Request::create('/'),
            static fn(): never => throw new \LogicException('The application ran.'),
        );

        self::assertSame(403, $response->getStatusCode());
    }

    /** @param \Closure(ResponseInterface): ResponseInterface $change */
    private static function middleware(\Closure $change): MiddlewareInterface
    {
        return new readonly class ($change) implements MiddlewareInterface {
            /** @param \Closure(ResponseInterface): ResponseInterface $change */
            public function __construct(private \Closure $change) {}

            #[\Override]
            public function process(ServerRequestInterface $request, RequestHandlerInterface $handler): ResponseInterface
            {
                return ($this->change)($handler->handle($request));
            }
        };
    }

    public function testGivesTheMiddlewareTheBody(): void
    {
        $seen = null;
        $middleware = self::middleware(static function (ResponseInterface $response): ResponseInterface {
            return $response;
        });
        $reader = new class ($seen) implements MiddlewareInterface {
            public function __construct(private ?string &$seen) {}

            #[\Override]
            public function process(ServerRequestInterface $request, RequestHandlerInterface $handler): ResponseInterface
            {
                $this->seen = (string) $request->getBody();

                return $handler->handle($request);
            }
        };
        $request = Request::create('https://app.example.com/pay', 'POST', content: '{"amount":1}');

        new ZitadelRequestAdapter()->through($reader, $request, static fn(Request $r): Response => new Response((string) $r->getContent()));

        self::assertSame('{"amount":1}', $seen);
        self::assertSame('{"amount":1}', $request->getContent());
    }

    public function testKeepsTheOrderOfTheQueryWithTheBody(): void
    {
        $request = Request::create('https://app.example.com/pay?b=2&a=1&a=0', 'POST', content: 'x');

        $psr = new ZitadelRequestAdapter()->toPsrWithBody($request);

        self::assertSame('b=2&a=1&a=0', $psr->getUri()->getQuery());
        self::assertSame('x', (string) $psr->getBody());
    }

    public function testCarriesTheVerdictOfTheHostedMode(): void
    {
        $request = Request::create('https://app.example.com/a');
        $request->attributes->set(ZitadelSessions::CHECKED, true);

        self::assertTrue(new ZitadelRequestAdapter()->toPsr($request)->getAttribute(ZitadelSessions::CHECKED));
    }
}
