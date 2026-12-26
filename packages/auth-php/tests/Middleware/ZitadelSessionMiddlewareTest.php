<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Middleware;

use Nyholm\Psr7\Response;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Tests\AuthTestCase;

final class ZitadelSessionMiddlewareTest extends AuthTestCase
{
    public function testGivesTheSessionToTheHandler(): void
    {
        $auth = $this->auth();
        $handler = new class implements RequestHandlerInterface {
            public function handle(ServerRequestInterface $request): ResponseInterface
            {
                $session = $request->getAttribute(ZitadelUserSession::class);

                return new Response($session instanceof ZitadelUserSession ? 200 : 401);
            }
        };
        $middleware = $auth->sessionMiddleware();

        self::assertSame(200, $middleware->process($this->request($this->logIn($auth)->cookies), $handler)->getStatusCode());
        self::assertSame(401, $middleware->process($this->request(), $handler)->getStatusCode());
    }

    public function testGivesTheCallerAndKeepsTheCookiesOfTheHandler(): void
    {
        $auth = $this->auth();
        $cookies = $this->logIn($auth)->cookies;
        $this->clock->advance(400);
        $this->issuer->answer('/token', ['access_token' => 'b', 'token_type' => 'Bearer', 'expires_in' => 300]);
        $handler = new class implements RequestHandlerInterface {
            public function handle(ServerRequestInterface $request): ResponseInterface
            {
                $status = $request->getAttribute(ZitadelPrincipal::class) instanceof ZitadelPrincipal ? 200 : 401;

                return new Response($status, ['Set-Cookie' => '__Host-zitadel-session=; Max-Age=0']);
            }
        };

        $response = $auth->sessionMiddleware()->process($this->request($cookies), $handler);

        self::assertSame(200, $response->getStatusCode());
        self::assertSame(['__Host-zitadel-session=; Max-Age=0'], $response->getHeader('Set-Cookie'));
    }
}
