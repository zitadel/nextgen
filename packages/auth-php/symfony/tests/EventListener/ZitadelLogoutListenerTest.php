<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Tests\EventListener;

use Nyholm\Psr7\Factory\Psr17Factory;
use PHPUnit\Framework\TestCase;
use Psr\Http\Message\RequestInterface;
use Symfony\Component\HttpFoundation\Request;
use Symfony\Component\HttpFoundation\Response;
use Symfony\Component\Security\Http\Event\LogoutEvent;
use Zitadel\Auth\Symfony\EventListener\ZitadelLogoutListener;
use Zitadel\Auth\Symfony\Tests\Fixtures;
use Zitadel\Auth\Symfony\ZitadelRequestAdapter;
use Zitadel\Auth\Testkit\ZitadelScriptedTransport;

final class ZitadelLogoutListenerTest extends TestCase
{
    public function testAnswersTheLogout(): void
    {
        $event = $this->logout('/auth/logout');

        self::assertSame(303, $event->getResponse()?->getStatusCode());
    }

    public function testLeavesTheLogoutOfAnotherFirewall(): void
    {
        self::assertNull($this->logout('/admin/logout')->getResponse());
    }

    private function logout(string $path): LogoutEvent
    {
        $event = new LogoutEvent(Request::create('http://localhost' . $path, 'POST'), null);
        new ZitadelLogoutListener(Fixtures::auth(), new ZitadelRequestAdapter(new Psr17Factory()))->onLogout($event);

        return $event;
    }

    public function testEndsTheSessionOfTheHostedModeAtZitadel(): void
    {
        $server = Fixtures::sessionServer();

        $response = $this->hostedLogout($server);

        self::assertContains('DELETE', array_map(static fn(RequestInterface $r): string => $r->getMethod(), $server->requests));
        self::assertSame('zitadel_session_abc', $response->headers->getCookies()[0]->getName());
    }

    public function testClearsTheCookieWhenZitadelDoesNotAnswer(): void
    {
        $server = Fixtures::sessionServer(500);

        $cookie = $this->hostedLogout($server)->headers->getCookies()[0];

        self::assertSame('zitadel_session_abc', $cookie->getName());
        self::assertTrue($cookie->isCleared());
    }

    public function testEndsTheSessionOfTheHostedModeNextToAnotherCallback(): void
    {
        $server = Fixtures::sessionServer();

        $response = $this->hostedLogout($server, '/oidc/done', '/oidc/logout');

        self::assertSame(303, $response->getStatusCode());
        self::assertContains('DELETE', array_map(static fn(RequestInterface $r): string => $r->getMethod(), $server->requests));
    }

    private function hostedLogout(ZitadelScriptedTransport $server, string $callbackPath = '/auth/callback', string $path = '/auth/logout'): Response
    {
        $request = Request::create('http://localhost' . $path, 'POST', cookies: ['zitadel_session_abc' => 'tok'], server: ['HTTP_ORIGIN' => 'http://localhost']);
        $event = new LogoutEvent($request, null);
        new ZitadelLogoutListener(Fixtures::hosted($server), new ZitadelRequestAdapter(new Psr17Factory()), $callbackPath)->onLogout($event);
        $response = $event->getResponse();
        self::assertNotNull($response);

        return $response;
    }
}
