<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Tests\EventListener;

use Nyholm\Psr7\Factory\Psr17Factory;
use PHPUnit\Framework\TestCase;
use Symfony\Component\HttpFoundation\Request;
use Symfony\Component\HttpFoundation\Response;
use Symfony\Component\HttpKernel\Event\RequestEvent;
use Symfony\Component\HttpKernel\Event\ResponseEvent;
use Symfony\Component\HttpKernel\HttpKernelInterface;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Failure\ZitadelTemporaryException;
use Zitadel\Auth\Session\ZitadelSessions;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Symfony\EventListener\ZitadelSessionListener;
use Zitadel\Auth\Symfony\Tests\Fixtures;
use Zitadel\Auth\Symfony\ZitadelRequestAdapter;
use Zitadel\Auth\ZitadelAuth;

final class ZitadelSessionListenerTest extends TestCase
{
    private ZitadelAuth $auth;

    private int $built = 0;

    #[\Override]
    protected function setUp(): void
    {
        $this->auth = Fixtures::auth();
    }

    public function testBuildsNothingWithoutASessionCookie(): void
    {
        $this->listen(Request::create('http://localhost/'));

        self::assertSame(0, $this->built);
    }

    public function testRemovesACallerThatTheRequestBrought(): void
    {
        $request = Request::create('http://localhost/');
        $request->attributes->set(ZitadelPrincipal::class, Fixtures::principal());

        $this->listen($request);

        self::assertNull($request->attributes->get(ZitadelPrincipal::class));
    }

    public function testReadsNoSessionCookieBehindAToken(): void
    {
        $request = Request::create('http://localhost/', cookies: $this->cookies());
        $request->headers->set('Authorization', 'Bearer nonsense');

        $this->listen($request);

        self::assertNull($request->attributes->get(ZitadelUserSession::class));
    }

    public function testLoadsTheSession(): void
    {
        $request = Request::create('http://localhost/', cookies: $this->cookies());

        $this->listen($request);

        self::assertInstanceOf(ZitadelUserSession::class, $request->attributes->get(ZitadelUserSession::class));
        self::assertInstanceOf(ZitadelPrincipal::class, $request->attributes->get(ZitadelPrincipal::class));
    }

    public function testLeavesTheRoutesOfTheLibraryAlone(): void
    {
        foreach (['/auth/login', '/auth/callback', '/auth/logout/callback', '/__nextgen/x'] as $path) {
            $this->listen(Request::create('http://localhost' . $path, cookies: $this->cookies()));
        }

        self::assertSame(0, $this->built);
        // Next to a callback of its own, the same routes are the library's.
        $listener = new \Zitadel\Auth\Symfony\EventListener\ZitadelSessionListener(
            static fn(): never => throw new \LogicException('The library was built.'),
            new \Zitadel\Auth\Symfony\ZitadelRequestAdapter(new \Nyholm\Psr7\Factory\Psr17Factory()),
            '/oidc/done',
        );
        $kernel = self::createStub(HttpKernelInterface::class);
        foreach (['/oidc/login', '/oidc/done', '/oidc/logout/callback'] as $path) {
            $listener->onRequest(new RequestEvent($kernel, Request::create('http://localhost' . $path, cookies: $this->cookies()), HttpKernelInterface::MAIN_REQUEST));
        }
    }

    public function testLoadsForTheLogoutSoThatItHasAUser(): void
    {
        $request = Request::create('http://localhost/auth/logout', 'POST', cookies: $this->cookies());

        $this->listen($request);

        self::assertInstanceOf(ZitadelPrincipal::class, $request->attributes->get(ZitadelPrincipal::class));
    }

    public function testWritesTheCookiesOfASlidSession(): void
    {
        $listener = $this->listener();
        $request = Request::create('http://localhost/', cookies: $this->cookies(age: 120));
        $kernel = self::createStub(HttpKernelInterface::class);
        $listener->onRequest(new RequestEvent($kernel, $request, HttpKernelInterface::MAIN_REQUEST));
        $response = new Response();

        $listener->onResponse(new ResponseEvent($kernel, $request, HttpKernelInterface::MAIN_REQUEST, $response));

        self::assertSame(['zitadel-session'], array_map(static fn($c): string => $c->getName(), $response->headers->getCookies()));
    }

    private function listener(): ZitadelSessionListener
    {
        return new ZitadelSessionListener(function (): ZitadelAuth {
            $this->built++;

            return $this->auth;
        }, new ZitadelRequestAdapter(new Psr17Factory()));
    }

    private function listen(Request $request): void
    {
        $event = new RequestEvent(self::createStub(HttpKernelInterface::class), $request, HttpKernelInterface::MAIN_REQUEST);
        $this->listener()->onRequest($event);
    }

    /** @return array<string, string> */
    private function cookies(int $age = 0): array
    {
        $session = Fixtures::issuer()->user('ada')->request(new Psr17Factory(), 'GET', 'https://api.example.com')
            ->getAttribute(ZitadelUserSession::class);
        self::assertInstanceOf(ZitadelUserSession::class, $session);
        $session = $session->withLastUsed(time() - $age);
        $cookies = [];
        foreach ($this->auth->sessions->save($session) as $cookie) {
            $cookies[$cookie->name] = $cookie->value;
        }

        return $cookies;
    }

    public function testKeepsAPublicPageWhenZitadelFails(): void
    {
        $server = Fixtures::sessionServer(500);
        $request = Request::create('http://localhost/', cookies: ['zitadel_session_abc' => 'tok']);
        $auth = Fixtures::hosted($server);

        [$event, $response] = $this->roundTrip($auth, $request);

        self::assertNull($event->getResponse());
        $mark = $request->attributes->get(ZitadelSessions::CHECKED);
        self::assertIsArray($mark);
        self::assertSame($auth->sessions, $mark[0]);
        self::assertInstanceOf(ZitadelTemporaryException::class, $mark[1]);
        self::assertNull($request->attributes->get(ZitadelPrincipal::class));
        self::assertSame([], $response->headers->getCookies());
        self::assertCount(1, $server->requests);
    }

    public function testMarksTheVerdictOfTheHostedModeWithItsSessions(): void
    {
        $request = Request::create('http://localhost/', cookies: ['zitadel_session' => 'tok']);
        $auth = Fixtures::hosted(Fixtures::sessionServer());

        $this->roundTrip($auth, $request);

        self::assertSame([$auth->sessions, true], $request->attributes->get(ZitadelSessions::CHECKED));
    }

    public function testCopiesTheSharedCookieOfTheHostedMode(): void
    {
        $request = Request::create('http://localhost/', cookies: ['zitadel_session' => 'tok']);

        [, $response] = $this->roundTrip(Fixtures::hosted(Fixtures::sessionServer()), $request);

        self::assertInstanceOf(ZitadelPrincipal::class, $request->attributes->get(ZitadelPrincipal::class));
        self::assertSame(['zitadel_session_abc'], array_map(static fn($c): string => $c->getName(), $response->headers->getCookies()));
        self::assertStringContainsString('no-store', (string) $response->headers->get('Cache-Control'));
        self::assertStringContainsString('private', (string) $response->headers->get('Cache-Control'));
    }

    public function testAsksNothingBeforeALogoutOfTheHostedMode(): void
    {
        $server = Fixtures::sessionServer();
        $request = Request::create('http://localhost/auth/logout', 'POST', cookies: ['zitadel_session_abc' => 'tok']);

        $this->roundTrip(Fixtures::hosted($server), $request);

        self::assertSame([], $server->requests);
    }

    /** @return array{RequestEvent, Response} */
    private function roundTrip(ZitadelAuth $auth, Request $request): array
    {
        $listener = new ZitadelSessionListener(static fn(): ZitadelAuth => $auth, new ZitadelRequestAdapter(new Psr17Factory()));
        $kernel = self::createStub(HttpKernelInterface::class);
        $event = new RequestEvent($kernel, $request, HttpKernelInterface::MAIN_REQUEST);
        $listener->onRequest($event);
        $response = new Response();
        $listener->onResponse(new ResponseEvent($kernel, $request, HttpKernelInterface::MAIN_REQUEST, $response));

        return [$event, $response];
    }

    public function testWritesTheHeadersOfAProofOnTheResponse(): void
    {
        $request = Request::create('http://localhost/api/a');
        $request->attributes->set(ZitadelRequestAdapter::PROOF_HEADERS, ['DPoP-Nonce' => 'n-1']);
        $event = new ResponseEvent(self::createStub(HttpKernelInterface::class), $request, HttpKernelInterface::MAIN_REQUEST, new Response());

        new ZitadelSessionListener(static fn() => Fixtures::auth(), new ZitadelRequestAdapter(new Psr17Factory()))->onResponse($event);

        self::assertSame('n-1', $event->getResponse()->headers->get('DPoP-Nonce'));
    }
}
