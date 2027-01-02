<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Middleware;

use Nyholm\Psr7\Response;
use PHPUnit\Framework\Attributes\DataProvider;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\MiddlewareInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Config\ZitadelLifetime;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Dialect\ZitadelExpectation;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Dialect\ZitadelTokenVerifierInterface;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Guard\ZitadelAllGuards;
use Zitadel\Auth\Guard\ZitadelGuardInterface;
use Zitadel\Auth\Guard\ZitadelRejectGuard;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Logout\ZitadelLogoutReceiverInterface;
use Zitadel\Auth\Middleware\ZitadelRouteHandler;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Tests\AuthTestCase;
use Zitadel\Auth\Tests\HostedFixture;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

final class MiddlewareTest extends AuthTestCase
{
    use HostedFixture;

    /** @param \Closure(self): void $case */
    #[DataProvider('sessionMiddlewareCases')]
    public function testSessionMiddleware(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function sessionMiddlewareCases(): iterable
    {
        yield 'gives the principal and the session' => [static function (self $t): void {
            $auth = $t->auth();
            $cookies = $t->logIn($auth)->cookies;

            self::assertSame('user-1+session', (string) $auth->sessionMiddleware()->process($t->request($cookies), self::echoing())->getBody());
        }];
        yield 'gives nothing without a session' => [static function (self $t): void {
            self::assertSame('', (string) $t->auth()->sessionMiddleware()->process($t->request(), self::echoing())->getBody());
        }];
        yield 'gives nothing to a cross-site write' => [static function (self $t): void {
            $auth = $t->auth();
            $cookies = $t->logIn($auth)->cookies;
            $request = $t->request($cookies, [], 'POST')->withHeader('Sec-Fetch-Site', 'cross-site');

            self::assertSame('', (string) $auth->sessionMiddleware()->process($request, self::echoing())->getBody());
        }];
        foreach (['refused' => [400, ''], 'failed' => [500, '+session']] as $name => [$status, $left]) {
            yield "names no caller after a {$name} renewal of an expired token" => [static function (self $t) use ($status, $left): void {
                $auth = $t->auth();
                $cookies = $t->logIn($auth)->cookies;
                $t->clock->advance(400);
                $t->issuer->answer('/token', ['error' => 'invalid_grant'], $status);

                self::assertSame($left, (string) $auth->sessionMiddleware()->process($t->request($cookies), self::echoing())->getBody());
            }];
        }
        yield 'a cookie that the handler set wins over a renewal' => [static function (self $t): void {
            $auth = $t->auth();
            $cookies = $t->logIn($auth)->cookies;
            $t->clock->advance(400);
            $t->issuer->answer('/token', ['access_token' => 'b', 'token_type' => 'Bearer', 'expires_in' => 300]);
            $deleting = new class implements RequestHandlerInterface {
                public function handle(ServerRequestInterface $request): ResponseInterface
                {
                    $status = $request->getAttribute(ZitadelPrincipal::class) instanceof ZitadelPrincipal ? 200 : 401;

                    return new Response($status, ['Set-Cookie' => '__Host-zitadel-session=; Max-Age=0']);
                }
            };
            $response = $auth->sessionMiddleware()->process($t->request($cookies), $deleting);

            self::assertSame(200, $response->getStatusCode());
            self::assertSame(['__Host-zitadel-session=; Max-Age=0'], $response->getHeader('Set-Cookie'));
        }];
    }

    public function testASessionMiddlewareOfAnotherInstanceDoesNotTakeTheCallerOfThisOne(): void
    {
        $auth = $this->auth();
        $cookies = $this->logIn($auth)->cookies;
        $config = new ZitadelAuthConfig(
            $this->issuer->issuer,
            new ZitadelClientId(self::CLIENT),
            new ZitadelSecret('client-secret'),
            'https://app.example.com/auth/callback',
            [new ZitadelSecret(str_repeat('o', 32))],
            new ZitadelLifetime(new \DateInterval('PT1H'), new \DateInterval('PT8H')),
        );
        $other = new ZitadelAuth($config, $this->http(), $this->cache, new ZitadelAuthOptions(clock: $this->clock));
        $handler = new readonly class ($other->sessionMiddleware(), self::echoing()) implements RequestHandlerInterface {
            public function __construct(private MiddlewareInterface $session, private RequestHandlerInterface $seen) {}

            public function handle(ServerRequestInterface $request): ResponseInterface
            {
                return $this->session->process($request, $this->seen);
            }
        };

        $login = $auth->guards->login();

        foreach ([$login, new ZitadelAllGuards($login, $login)] as $guard) {
            $response = $auth->guards->middleware($guard)->process($this->request($cookies), $handler);

            self::assertSame('', (string) $response->getBody());
        }
    }

    public function testHandsTheTokenCallerNotTheSessionOfAnotherUserBehindTheGuardsOfTwoInstances(): void
    {
        [$auth, $other, $request] = $this->twoInstances();
        $session = self::chain($auth->sessionMiddleware(), self::echoing());
        $second = self::chain($other->guards->middleware($this->api($other)), $session);
        $response = $auth->guards->middleware($this->api($auth))->process($request, $second);

        self::assertSame(200, $response->getStatusCode());
        self::assertSame('bob', (string) $response->getBody());
    }

    public function testHandsTheTokenCallerToTheHandlerBehindASessionWithoutAPrincipal(): void
    {
        [$auth, , $request] = $this->twoInstances();
        $this->clock->advance(400);
        $this->issuer->answer('/token', ['error' => 'invalid_grant'], 500);
        $now = $this->clock->now()->getTimestamp();
        $token = $this->issuer->sign(['aud' => 'https://orders.example.com', 'sub' => 'bob', 'auth_time' => $now], $now);
        $resource = self::chain($auth->guards->middleware($this->api($auth)), self::echoing());

        $response = $auth->sessionMiddleware()->process($request->withHeader('Authorization', 'Bearer ' . $token), $resource);

        self::assertSame('bob', (string) $response->getBody());
    }

    public function testHandsTheTokenCallerToTheHandlerBehindAResourceGuard(): void
    {
        [$auth, , $request] = $this->twoInstances();
        $session = self::chain($auth->sessionMiddleware(), self::echoing());

        $response = $auth->guards->middleware($this->api($auth))->process($request, $session);

        self::assertSame('bob', (string) $response->getBody());
    }

    public function testABadTokenIsRefusedWithAGoodCookie(): void
    {
        $auth = $this->auth();
        $cookies = $this->logIn($auth)->cookies;
        $request = $this->request($cookies)->withHeader('Authorization', 'Bearer nonsense');
        $session = self::chain($auth->sessionMiddleware(), self::echoing());

        $response = $auth->guards->middleware($auth->guards->login())->process($request, $session);

        self::assertSame(401, $response->getStatusCode());
        self::assertSame('', (string) $response->getBody());
    }

    public function testALoginGuardDoesNotUseTheCookieBehindAToken(): void
    {
        [$auth, , $request] = $this->twoInstances();

        $response = $auth->guards->middleware($auth->guards->login())->process($request, self::echoing());

        self::assertSame(401, $response->getStatusCode());
        self::assertSame('', (string) $response->getBody());
    }

    public function testRefusesTwoInstancesThatFindDifferentCallers(): void
    {
        [$outer, $outerGuard] = $this->verifying('ada');
        [$inner, $innerGuard] = $this->verifying('bob');
        $now = $this->clock->now()->getTimestamp();
        $token = $this->issuer->sign(['aud' => 'https://orders.example.com', 'sub' => 'ada', 'auth_time' => $now], $now);
        $request = $this->request()->withHeader('Authorization', 'Bearer ' . $token);
        $handler = self::chain(
            $outer->guards->middleware($outerGuard),
            self::chain($inner->guards->middleware($innerGuard), self::echoing()),
        );

        self::assertSame(403, $handler->handle($request)->getStatusCode());
    }

    public function testDoesNotExposeTheFirstSessionToAnotherInstanceBehindAllGuards(): void
    {
        [$auth, $other, $request] = $this->twoInstances();
        $all = new ZitadelAllGuards($other->guards->signedOut('/home'), $auth->guards->login());
        $session = self::chain($other->sessionMiddleware(), self::echoing());

        $response = $auth->guards->middleware($all)->process($request->withoutHeader('Authorization'), $session);

        self::assertSame('', (string) $response->getBody());
    }

    public function testDoesNotTakeTheCookieOfAnotherInstanceBehindAToken(): void
    {
        [$auth, $other, $request] = $this->twoInstances();
        $resource = self::chain($other->guards->middleware($this->api($other)), self::echoing());
        $session = self::chain($other->sessionMiddleware(), $resource);

        $response = $auth->guards->middleware($auth->guards->login())->process($request, $session);

        self::assertSame(401, $response->getStatusCode());
    }

    public function testASessionlessTokenGuardsCallerReachesTheHandlerBehindTheSessionMiddleware(): void
    {
        [$auth, , $request] = $this->twoInstances();
        $guard = new ZitadelRejectGuard(
            $auth->verifiers->local(),
            [ZitadelPrincipalKind::User],
            new ZitadelExpectation($this->issuer->issuer, [new ZitadelAudience('https://orders.example.com')]),
        );
        $session = self::chain($auth->sessionMiddleware(), self::echoing());

        $response = $auth->guards->middleware($guard)->process($request, $session);

        self::assertSame('bob', (string) $response->getBody());
    }

    /** @return array{ZitadelAuth, ZitadelGuardInterface} the instance and its guard of the API, which finds `$user` for any token */
    private function verifying(string $user): array
    {
        $principal = new ZitadelPrincipal(ZitadelPrincipalKind::User, new ZitadelUserId($user), new ZitadelClaims([]));
        $verifier = new readonly class ($principal) implements ZitadelTokenVerifierInterface {
            public function __construct(private ZitadelPrincipal $principal) {}

            #[\Override]
            public function verify(ZitadelAccessToken $token, ZitadelExpectation $want): ZitadelPrincipal
            {
                return $this->principal;
            }
        };
        $config = new ZitadelAuthConfig(
            $this->issuer->issuer,
            new ZitadelClientId(self::CLIENT),
            new ZitadelSecret('client-secret'),
            'https://app.example.com/auth/callback',
            [new ZitadelSecret(str_repeat('o', 32))],
            new ZitadelLifetime(new \DateInterval('PT1H'), new \DateInterval('PT8H')),
        );

        $auth = new ZitadelAuth($config, $this->http(), $this->cache, new ZitadelAuthOptions(clock: $this->clock, tokenVerifier: $verifier));

        return [$auth, $auth->resource(new ZitadelResourceUrl('https://orders.example.com'), verifier: $verifier)->guard()];
    }

    private function api(ZitadelAuth $auth): ZitadelGuardInterface
    {
        return $auth->resource(new ZitadelResourceUrl('https://orders.example.com'))->guard();
    }

    /** @return array{ZitadelAuth, ZitadelAuth, ServerRequestInterface} */
    private function twoInstances(): array
    {
        $auth = $this->auth();
        $cookies = $this->logIn($auth)->cookies;
        $now = $this->clock->now()->getTimestamp();
        $token = $this->issuer->sign(['aud' => 'https://orders.example.com', 'sub' => 'bob', 'auth_time' => $now], $now);

        return [$auth, $this->otherInstance(), $this->request($cookies)->withHeader('Authorization', 'Bearer ' . $token)];
    }

    private static function chain(MiddlewareInterface $middleware, RequestHandlerInterface $next): RequestHandlerInterface
    {
        return new readonly class ($middleware, $next) implements RequestHandlerInterface {
            public function __construct(private MiddlewareInterface $middleware, private RequestHandlerInterface $next) {}

            public function handle(ServerRequestInterface $request): ResponseInterface
            {
                return $this->middleware->process($request, $this->next);
            }
        };
    }

    private function otherInstance(): ZitadelAuth
    {
        $config = new ZitadelAuthConfig(
            $this->issuer->issuer,
            new ZitadelClientId(self::CLIENT),
            new ZitadelSecret('client-secret'),
            'https://app.example.com/auth/callback',
            [new ZitadelSecret(str_repeat('o', 32))],
            new ZitadelLifetime(new \DateInterval('PT1H'), new \DateInterval('PT8H')),
        );

        return new ZitadelAuth($config, $this->http(), $this->cache, new ZitadelAuthOptions(clock: $this->clock));
    }

    /** A handler that writes who is logged in. */
    private static function echoing(): RequestHandlerInterface
    {
        return new class implements RequestHandlerInterface {
            public function handle(ServerRequestInterface $request): ResponseInterface
            {
                $principal = $request->getAttribute(ZitadelPrincipal::class);
                $session = $request->getAttribute(ZitadelUserSession::class);

                return new Response(200, [], ($principal instanceof ZitadelPrincipal ? $principal->id->value : '')
                    . ($session instanceof ZitadelUserSession ? '+session' : ''));
            }
        };
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('routeConfigurationCases')]
    public function testRouteConfiguration(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function routeConfigurationCases(): iterable
    {
        yield 'a relative receiver path' => [static function (self $t): void {
            $t->refusesAReceiverAt('a');
        }];
        yield 'a pattern as receiver path' => [static function (self $t): void {
            $t->refusesAReceiverAt('/{x}');
        }];
        yield 'GET /auth/login' => [static function (self $t): void {
            self::assertSame(302, $t->auth()->routes()->handle($t->request(method: 'GET', path: '/auth/login'))->getStatusCode());
        }];
        yield 'GET /auth/callback' => [static function (self $t): void {
            $response = $t->auth()->routes()->handle($t->request(method: 'GET', path: '/auth/callback'));
            self::assertSame(400, $response->getStatusCode());
            self::assertSame('callback_invalid', (string) $response->getBody());
            self::assertSame('no-store', $response->getHeaderLine('Cache-Control'));
        }];
        yield 'GET /auth/logout' => [static function (self $t): void {
            self::assertSame(404, $t->auth()->routes()->handle($t->request(method: 'GET', path: '/auth/logout'))->getStatusCode());
        }];
        yield 'POST /auth/logout' => [static function (self $t): void {
            self::assertSame(303, $t->auth()->routes()->handle($t->request(method: 'POST', path: '/auth/logout'))->getStatusCode());
        }];
        yield 'GET /auth/logout/callback' => [static function (self $t): void {
            self::assertSame(400, $t->auth()->routes()->handle($t->request(method: 'GET', path: '/auth/logout/callback'))->getStatusCode());
        }];
        yield 'GET /auth/backchannel-logout' => [static function (self $t): void {
            self::assertSame(404, $t->auth()->routes()->handle($t->request(method: 'GET', path: '/auth/backchannel-logout'))->getStatusCode());
        }];
        yield 'GET /other' => [static function (self $t): void {
            self::assertSame(404, $t->auth()->routes()->handle($t->request(method: 'GET', path: '/other'))->getStatusCode());
        }];
        yield 'the login refuses a resource that is no address' => [static function (self $t): void {
            $request = $t->request(query: ['resource' => 'nonsense'], path: '/auth/login');

            self::assertSame(400, $t->auth()->routes()->handle($request)->getStatusCode());
        }];
        yield 'the first resource of several counts' => [static function (self $t): void {
            $request = new \Nyholm\Psr7\ServerRequest('GET', 'https://app.example.com/auth/login?resource=https%3A%2F%2Fpay.test&resource=nonsense');

            self::assertSame(302, $t->auth()->routes()->handle($request)->getStatusCode());
        }];
        yield 'an expired token that cannot be renewed yet' => [static function (self $t): void {
            $auth = $t->auth();
            $cookies = $t->logIn($auth)->cookies;
            $t->issuer->answer('/token', ['error' => 'invalid_grant'], 400);
            $t->clock->advance(330);
            $handler = self::createStub(\Psr\Http\Server\RequestHandlerInterface::class);
            $response = $auth->sessionMiddleware()->process($t->request($cookies), $handler);

            self::assertSame(503, $response->getStatusCode());
            self::assertSame('5', $response->getHeaderLine('Retry-After'));
            $guard = $auth->guards->login()->decide($t->request($cookies));
            self::assertInstanceOf(\Zitadel\Auth\Guard\ZitadelRefuse::class, $guard);
            self::assertSame(503, $guard->status);
        }];
        yield 'the routes are next to the callback' => [static function (self $t): void {
            $config = $t->config();
            $auth = new \Zitadel\Auth\ZitadelAuth(new \Zitadel\Auth\Config\ZitadelAuthConfig(
                $config->issuer,
                $config->clientId,
                $config->clientSecret,
                'https://app.example.com/sign/callback/',
                $config->secrets,
                $config->lifetime,
            ), $t->http(), $t->cache, new \Zitadel\Auth\ZitadelAuthOptions(clock: $t->clock));

            self::assertSame(302, $auth->routes()->handle($t->request(path: '/sign/login'))->getStatusCode());
            self::assertSame(404, $auth->routes()->handle($t->request(path: '/auth/login'))->getStatusCode());
            $redirect = $auth->guards->login()->decide($t->request()->withHeader('Accept', 'text/html'));
            self::assertInstanceOf(\Zitadel\Auth\Login\ZitadelRedirect::class, $redirect);
            self::assertStringStartsWith('/sign/login?', $redirect->location->toString());
        }];
        yield 'a cookie of the handler wins' => [static function (self $t): void {
            $auth = $t->auth();
            $cookies = $t->logIn($auth)->cookies;
            $t->clock->advance(90);
            $handler = self::createStub(\Psr\Http\Server\RequestHandlerInterface::class);
            $handler->method('handle')->willReturn(new \Nyholm\Psr7\Response(200, ['Set-Cookie' => '__Host-zitadel-session=mine']));
            $response = $auth->guards->middleware($auth->guards->login())->process($t->request($cookies), $handler);
            $own = array_filter($response->getHeader('Set-Cookie'), static fn(string $line): bool => str_starts_with($line, '__Host-zitadel-session='));

            self::assertSame(['__Host-zitadel-session=mine'], array_values($own));
        }];
        yield 'the login takes a resource' => [static function (self $t): void {
            $request = $t->request(query: ['resource' => 'https://pay.test'], path: '/auth/login');

            self::assertStringContainsString('resource=https%3A%2F%2Fpay.test', $t->auth()->routes()->handle($request)->getHeaderLine('Location'));
        }];
    }

    private function refusesAReceiverAt(string $path): void
    {
        $auth = $this->auth();
        $receiver = new class implements ZitadelLogoutReceiverInterface {
            public function receive(ServerRequestInterface $request): ResponseInterface
            {
                return new Response();
            }
        };
        try {
            new ZitadelRouteHandler($auth->login, $auth->logout, $this->http(), receivers: [$path => $receiver]);
            self::fail('The routes were accepted: ' . $path);
        } catch (ZitadelConfigInvalidException $e) {
            self::assertStringContainsString('logoutReceivers', $e->getMessage());
        }
    }

    public function testACopiedSessionIsNotCached(): void
    {
        $response = $this->hostedAuth()->sessionMiddleware()->process($this->browse('GET', '/', [self::SHARED => 'live']), self::page());

        self::assertSame('ada', (string) $response->getBody());
        self::assertStringStartsWith(self::OWN . '=live;', $response->getHeaderLine('Set-Cookie'));
        self::assertSame('private, no-store', $response->getHeaderLine('Cache-Control'));
    }

    public function testAPublicPageRendersWithoutAVerdict(): void
    {
        $this->override = static fn(): ResponseInterface => self::json(500, []);
        $response = $this->hostedAuth()->sessionMiddleware()->process($this->browse('GET', '/', [self::OWN => 'live']), self::page());

        self::assertSame(200, $response->getStatusCode());
        self::assertSame('visitor', (string) $response->getBody());
        self::assertSame([], $response->getHeader('Set-Cookie'));
    }

    public function testAGuardBehindTheMiddlewareAsksOnce(): void
    {
        $this->override = static fn(): ResponseInterface => self::json(500, []);
        $auth = $this->hostedAuth();
        $guarded = new readonly class ($auth->guards->middleware($auth->guards->login()), self::page()) implements RequestHandlerInterface {
            public function __construct(private MiddlewareInterface $guard, private RequestHandlerInterface $page) {}

            public function handle(ServerRequestInterface $request): ResponseInterface
            {
                return $this->guard->process($request, $this->page);
            }
        };
        $response = $auth->sessionMiddleware()->process($this->browse('GET', '/', [self::OWN => 'live']), $guarded);

        self::assertSame(503, $response->getStatusCode());
        self::assertCount(1, $this->server()->requests);
    }

    public function testTheProxiedCallsAreNotProbed(): void
    {
        $middleware = $this->hostedAuth()->sessionMiddleware();
        foreach (['/__nextgen/api/v1/x', '/.well-known/oauth-authorization-server/__nextgen/oauth/abc', '/auth/logout'] as $path) {
            $middleware->process($this->browse('GET', $path, [self::OWN => 'live']), self::page());
        }

        self::assertSame([], $this->server()->requests);
    }
}
