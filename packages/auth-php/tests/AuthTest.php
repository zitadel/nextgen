<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests;

use Nyholm\Psr7\Response;
use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\Attributes\TestWith;
use Psr\Http\Message\RequestInterface;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Message\UriInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Credential\ZitadelPublicCredential;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelLoginRequiredException;
use Zitadel\Auth\Guard\ZitadelActorGuard;
use Zitadel\Auth\Guard\ZitadelGuardMiddleware;
use Zitadel\Auth\Guard\ZitadelLoginGuard;
use Zitadel\Auth\Guard\ZitadelRefuse;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelProjectId;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Logout\ZitadelLogout;
use Zitadel\Auth\Logout\ZitadelLogoutReceiverInterface;
use Zitadel\Auth\Permission\ZitadelAction;
use Zitadel\Auth\Permission\ZitadelAnswer;
use Zitadel\Auth\Permission\ZitadelDeciderInterface;
use Zitadel\Auth\Permission\ZitadelObjectRef;
use Zitadel\Auth\Permission\ZitadelQuestion;
use Zitadel\Auth\Resource\ZitadelProtectedResource;
use Zitadel\Auth\Session\ZitadelHostedSession;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Testkit\ZitadelFakeIssuer;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

final class AuthTest extends AuthTestCase
{
    use HostedFixture;

    #[\Override]
    protected function setUp(): void
    {
        parent::setUp();
        // The issuer and the library read one clock.
        $this->issuer = new ZitadelFakeIssuer($this->factory, $this->factory, clock: $this->clock);
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('routeSteps')]
    public function testLoginAndLogoutThroughTheRoutes(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function routeSteps(): iterable
    {
        yield 'a guarded page sends a visitor to the login' => [static function (self $t): void {
            $jar = [];
            self::assertSame(302, $t->orders($t->auth(), $jar)->getStatusCode());
        }];
        yield 'the callback starts the session' => [static function (self $t): void {
            $jar = [];
            self::assertSame(303, $t->signIn($t->auth(), $jar)->getStatusCode());
        }];
        yield 'a logout receiver of the application' => [static function (self $t): void {
            $receiver = new class implements ZitadelLogoutReceiverInterface {
                public function receive(ServerRequestInterface $request): ResponseInterface
                {
                    return new Response(202);
                }
            };
            $own = $t->auth(new ZitadelAuthOptions(clock: $t->clock, logoutReceivers: ['own' => $receiver]))->routes();
            self::assertSame(202, $own->handle($t->request(method: 'POST', path: '/auth/own'))->getStatusCode());
        }];
    }

    public function testLogsInToReachTheProtectedPage(): void
    {
        $auth = $this->auth();
        $jar = [];
        $this->signIn($auth, $jar);

        self::assertSame('orders of ada', (string) $this->orders($auth, $jar)->getBody());
    }

    public function testLogsOutAtTheServerAndRevokesTheTokens(): void
    {
        $auth = $this->auth();
        $jar = [];
        $this->signIn($auth, $jar);

        $logout = $this->keep($jar, $auth->routes()->handle($this->visit($jar, '/auth/logout', 'POST')));

        self::assertSame(303, $logout->getStatusCode());
        self::assertSame('/logout', parse_url($logout->getHeaderLine('Location'), PHP_URL_PATH));
        self::assertContains('/revoke', array_map(static fn(RequestInterface $r): string => $r->getUri()->getPath(), $this->issuer->requests));
    }

    public function testReturnsFromTheLogoutToTheNamedPageLoggedOut(): void
    {
        $auth = $this->auth();
        $jar = [];
        $this->signIn($auth, $jar);
        $logout = $this->keep($jar, $auth->routes()->handle($this->visit($jar, '/auth/logout?return_to=%2Fbye', 'POST')));
        parse_str((string) parse_url($logout->getHeaderLine('Location'), PHP_URL_QUERY), $end);

        $back = $this->keep($jar, $auth->routes()->handle(
            $this->visit($jar, '/auth/logout/callback')->withQueryParams(['state' => $end['state'] ?? null]),
        ));

        self::assertSame(303, $back->getStatusCode());
        self::assertSame('/bye', $back->getHeaderLine('Location'));
        self::assertSame(302, $this->orders($auth, $jar)->getStatusCode());
    }

    public function testServesTheReservedPathAndHasNoLoginRoute(): void
    {
        $routes = $this->hosted();

        self::assertSame(200, $routes->handle($this->request(path: '/__nextgen/api/v1/x'))->getStatusCode());
        self::assertSame(404, $routes->handle($this->request(path: '/auth/login'))->getStatusCode());
        $asked = array_last($this->issuer->requests);
        self::assertInstanceOf(RequestInterface::class, $asked);
        self::assertSame('/api/v1/x', $asked->getUri()->getPath());
    }

    /** @param array<string, string> $jar */
    private function orders(ZitadelAuth $auth, array $jar, string $address = '/orders'): ResponseInterface
    {
        $page = new class implements RequestHandlerInterface {
            public function handle(ServerRequestInterface $request): ResponseInterface
            {
                $session = $request->getAttribute(ZitadelUserSession::class);

                return new Response(200, body: 'orders of ' . ($session instanceof ZitadelUserSession ? $session->userId->value : '?'));
            }
        };

        return new ZitadelGuardMiddleware($auth->guards->login(), $this->http())->process($this->visit($jar, $address), $page);
    }

    /**
     * Visits the page, logs in and returns the answer of the callback.
     *
     * @param array<string, string> $jar
     */
    private function signIn(ZitadelAuth $auth, array &$jar): ResponseInterface
    {
        $routes = $auth->routes();
        $start = $this->orders($auth, $jar);
        $login = $this->keep($jar, $routes->handle($this->visit($jar, $start->getHeaderLine('Location'))));
        parse_str((string) parse_url($login->getHeaderLine('Location'), PHP_URL_QUERY), $query);
        $this->issuer->answer('/token', [
            'access_token' => 'access-1',
            'refresh_token' => 'refresh-1',
            'token_type' => 'Bearer',
            'expires_in' => 300,
            'id_token' => $this->issuer->sign(
                ['aud' => self::CLIENT, 'sub' => 'ada', 'nonce' => $query['nonce'] ?? null],
                $this->clock->now()->getTimestamp(),
                'JWT',
            ),
        ]);

        return $this->keep($jar, $routes->handle(
            $this->visit($jar, '/auth/callback')->withQueryParams(['code' => 'c', 'state' => $query['state'] ?? null]),
        ));
    }

    /** @return iterable<string, array{string, string, int}> */
    public static function crossSiteLogoutProvider(): iterable
    {
        yield 'answers a cross-site logout with 403' => ['Sec-Fetch-Site', 'cross-site', 403];
        yield 'answers a same-site logout with 403' => ['Sec-Fetch-Site', 'same-site', 403];
        yield 'refuses a form of another site' => ['Origin', 'https://evil.example.com', 403];
        yield 'lets a same-origin logout through' => ['Sec-Fetch-Site', 'same-origin', 303];
        yield 'lets an own-origin logout through' => ['Origin', 'https://app.example.com', 303];
    }

    #[DataProvider('crossSiteLogoutProvider')]
    public function testCrossSiteLogoutIsRefused(string $header, string $value, int $status): void
    {
        $logout = $this->request(method: 'POST', path: '/auth/logout')->withHeader($header, $value);

        self::assertSame($status, $this->auth()->routes()->handle($logout)->getStatusCode());
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('apiCases')]
    public function testProtectedApi(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function apiCases(): iterable
    {
        yield 'the issuer is discovered' => [static function (self $t): void {
            $auth = $t->auth();
            $auth->ready();
            self::assertSame($t->issuer->issuer->value, $auth->metadata()->issuer->value);
        }];
        yield 'a role of the token' => [static function (self $t): void {
            $principal = $t->principal($auth = $t->auth());
            self::assertTrue($auth->can($principal, new ZitadelRole('admin')));
        }];
        yield 'a scope of the token' => [static function (self $t): void {
            $principal = $t->principal($auth = $t->auth());
            self::assertTrue($auth->can($principal, new \Zitadel\Auth\Identifier\ZitadelScope('a')));
        }];
        yield 'objects without a decider' => [static function (self $t): void {
            $principal = $t->principal($auth = $t->auth());
            $t->expectException(ZitadelConfigInvalidException::class);
            $auth->canAll($principal, new ZitadelAction('view'), [new ZitadelObjectRef('d', '1')]);
        }];
        yield 'no objects' => [static function (self $t): void {
            $principal = $t->principal($auth = $t->auth());
            self::assertSame([], $auth->decideAll($principal, new ZitadelAction('view'), []));
        }];
    }

    public function testVerifiesATokenOfTheAPI(): void
    {
        $principal = $this->principal($this->auth());

        self::assertSame('ada', $principal->claims()->string('sub'));
    }

    public function testRefusesAnActionThatNoDeciderAnswers(): void
    {
        $principal = $this->principal($auth = $this->auth());
        $this->expectException(ZitadelConfigInvalidException::class);

        $auth->can($principal, new ZitadelAction('x'));
    }

    public function testBuildsAStepUpGuard(): void
    {
        self::assertInstanceOf(\Zitadel\Auth\Internal\AfterLogin::class, $this->auth()->guards->stepUp(new ZitadelAssurance(mfa: true)));
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('configurations')]
    public function testConfiguration(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function configurations(): iterable
    {
        yield 'an API has role guards' => [static function (self $t): void {
            self::assertNotNull($t->api()->guards->role(new ZitadelRole('a')));
        }];
        yield 'login guard need web login' => [static function (self $t): void {
            $t->expectException(ZitadelConfigInvalidException::class);
            $t->api()->guards->login();
        }];
        yield 'web login guards by login' => [static function (self $t): void {
            self::assertInstanceOf(ZitadelLoginGuard::class, $t->auth()->defaultGuard());
        }];
        yield 'a given default guard' => [static function (self $t): void {
            $guard = new ZitadelActorGuard();
            self::assertSame($guard, $t->auth(new ZitadelAuthOptions(defaultGuard: $guard))->defaultGuard());
        }];
    }

    public function testRefusesAMissingIssuer(): void
    {
        $this->refuses('issuer', static fn(): ZitadelAuth => new ZitadelAuth(new ZitadelAuthConfig('', new ZitadelClientId('app')), $this->http(), $this->cache));
    }

    public function testRefusesASecretAndACredentialTogether(): void
    {
        $this->refuses('clientSecret', fn(): ZitadelAuth => $this->auth(new ZitadelAuthOptions(credential: new ZitadelPublicCredential(new ZitadelClientId('app')))));
    }

    public function testRefusesAPlainHttpRedirectAddress(): void
    {
        $this->refuses('redirectUrl', fn(): ZitadelAuth => new ZitadelAuth(
            new ZitadelAuthConfig($this->issuer->issuer, new ZitadelClientId('app'), redirectUrl: 'http://app.example.com/cb', secrets: [new ZitadelSecret(str_repeat('k', 32))], lifetime: $this->config()->lifetime),
            $this->http(),
            $this->cache,
        ));
    }

    public function testGivesItsCacheAndClockNotItsTransport(): void
    {
        $auth = $this->auth();

        self::assertSame($auth->services->cache, $auth->cache());
        self::assertSame($auth->services->clock, $auth->clock());
        self::assertFalse(property_exists($auth, 'http'));
    }

    public function testMakesNoCallWhenItIsBuilt(): void
    {
        $this->api();

        self::assertSame([], $this->issuer->requests);
    }

    public function testReadsMetadataAndKeysWhenAsked(): void
    {
        $this->api()->ready();

        self::assertSame(['/.well-known/openid-configuration', '/keys'], array_map(static fn(RequestInterface $r): string => $r->getUri()->getPath(), $this->issuer->requests));
    }

    public function testWorksAsAnApiWithoutWebSettings(): void
    {
        $api = $this->api();

        $this->refuses('redirectUrl', static fn(): ZitadelLogout => $api->logout);
        $this->refuses('redirectUrl', static fn(): mixed => $api->login->start());
        self::assertInstanceOf(ZitadelProtectedResource::class, $api->resource(new ZitadelResourceUrl('https://a.example')));
    }

    public function testHasNoSessionsWithoutWebSettings(): void
    {
        $api = $this->api();

        $this->refuses('redirectUrl', static fn(): mixed => $api->sessions);
        $this->refuses('redirectUrl', static fn(): mixed => $api->sessionMiddleware());
    }

    public function testHasADefaultGuardWithoutWebSettings(): void
    {
        $answer = $this->api()->defaultGuard()->decide($this->request());

        self::assertInstanceOf(ZitadelRefuse::class, $answer);
        self::assertSame([401, ZitadelErrorCode::LoginRequired], [$answer->status, $answer->errorCode]);
    }

    /** @param array<string, string> $jar */
    private function visit(array $jar, string $address, string $method = 'GET'): ServerRequest
    {
        parse_str((string) parse_url($address, PHP_URL_QUERY), $query);

        return new ServerRequest($method, 'https://app.example.com' . parse_url($address, PHP_URL_PATH))
            ->withHeader('Accept', 'text/html')
            ->withCookieParams($jar)
            ->withQueryParams($query);
    }

    /** @param array<string, string> $jar */
    private function keep(array &$jar, ResponseInterface $response): ResponseInterface
    {
        foreach ($response->getHeader('Set-Cookie') as $line) {
            [$name, $value] = explode('=', explode(';', $line)[0], 2);
            if ($value === '' || str_contains($line, 'Max-Age=0')) {
                unset($jar[$name]);
            } else {
                $jar[$name] = rawurldecode($value);
            }
        }

        return $response;
    }

    public function testAnswersTrueOrFalseAndDecideGivesTheWholeAnswer(): void
    {
        $auth = $this->auth();
        $principal = $this->principal($auth);

        self::assertTrue($auth->can($principal, new ZitadelRole('admin')));
        self::assertFalse($auth->can($principal, new ZitadelRole('other')));
        self::assertFalse($auth->decide($principal, new ZitadelRole('other'))->allowed);
    }

    public function testAnswersFalseForOneRefusedObjectAndDecideAllKeepsTheOrder(): void
    {
        $decider = new class implements ZitadelDeciderInterface {
            public function decide(array $questions): array
            {
                return array_map(
                    static fn(ZitadelQuestion $q): ZitadelAnswer => new ZitadelAnswer($q->object?->id === '1', 'by id'),
                    $questions,
                );
            }
        };
        $auth = $this->auth(new ZitadelAuthOptions(clock: $this->clock, decider: $decider));
        $principal = $this->principal($auth);
        $view = new ZitadelAction('view');
        $allowed = new ZitadelObjectRef('d', '1');
        $denied = new ZitadelObjectRef('d', '2');

        self::assertTrue($auth->canAll($principal, $view, [$allowed]));
        self::assertFalse($auth->canAll($principal, $view, [$allowed, $denied]));
        self::assertTrue($auth->canAll($principal, $view, []));
        self::assertSame([true, false], array_column($auth->decideAll($principal, $view, [$allowed, $denied]), 'allowed'));
    }

    private function principal(ZitadelAuth $auth): \Zitadel\Auth\Dialect\ZitadelPrincipal
    {
        $user = $this->issuer->user('ada')->inTeam(new ZitadelTeamId('acme'))->withRole(new ZitadelRole('admin'))
            ->withScope(new \Zitadel\Auth\Identifier\ZitadelScope('a'));

        return $auth->resource(new ZitadelResourceUrl('https://orders.example.com'))
            ->verify($this->issuer->token($user, 'https://orders.example.com'));
    }

    private function api(): ZitadelAuth
    {
        return new ZitadelAuth($this->issuer->config(), $this->http(), $this->cache);
    }

    private function refuses(string $field, \Closure $build): void
    {
        try {
            $build();
            self::fail('Accepted a wrong ' . $field);
        } catch (ZitadelConfigInvalidException $error) {
            self::assertSame($field, $error->field);
        }
    }

    private function hosted(): \Psr\Http\Server\RequestHandlerInterface
    {
        $source = new ZitadelHostedSession(new ZitadelProjectId('p'), new ZitadelSecret('s'), $this->http(), $this->clock);

        return $this->auth(new ZitadelAuthOptions(sessionSource: $source, clock: $this->clock))->routes();
    }

    public function testIsReadyWithoutACall(): void
    {
        $config = ZitadelAuthConfig::fromEnv(['ZITADEL_URL' => self::SERVER, 'ZITADEL_PROJECT_ID' => 'abc', 'ZITADEL_PROJECT_SECRET' => 's']);
        $auth = $this->hostedAuth($config);
        $auth->ready();

        self::assertTrue($auth->hosted);
        self::assertSame([], $this->server()->requests);
    }

    /** @return iterable<string, array{string}> */
    public static function hostedOidcPathsProvider(): iterable
    {
        yield 'serves no /auth/login' => ['/auth/login'];
        yield 'serves no /auth/callback' => ['/auth/callback'];
        yield 'serves no /auth/logout/callback' => ['/auth/logout/callback'];
        yield 'serves no /auth/backchannel-logout' => ['/auth/backchannel-logout'];
    }

    #[DataProvider('hostedOidcPathsProvider')]
    public function testServesNoOidcPath(string $path): void
    {
        self::assertSame(404, $this->hostedAuth()->routes()->handle($this->browse('GET', $path))->getStatusCode());
    }

    public function testServesTheOAuthMetadataOfTheHostedApp(): void
    {
        self::assertSame(200, $this->hostedAuth()->routes()->handle($this->browse('GET', '/.well-known/oauth-authorization-server/__nextgen/oauth/abc'))->getStatusCode());
    }

    public function testEndsItAtZitadel(): void
    {
        $response = $this->hostedAuth()->routes()->handle(
            $this->browse('POST', '/auth/logout?return_to=/bye', [self::OWN => 'live'], ['Sec-Fetch-Site' => 'same-origin']),
        );

        self::assertSame(303, $response->getStatusCode());
        self::assertSame('/bye', $response->getHeaderLine('Location'));
        self::assertStringStartsWith(self::OWN . '=;', $response->getHeaderLine('Set-Cookie'));
        self::assertSame('DELETE', $this->sent()->getMethod());
    }

    public function testAnswers401WithoutARedirect(): void
    {
        $auth = $this->hostedAuth();
        $guard = $auth->guards->all($auth->guards->login(), $auth->guards->stepUp(new ZitadelAssurance(mfa: true)));
        $result = $guard->decide($this->browse('GET', '/', [self::OWN => 'live']));

        self::assertInstanceOf(ZitadelRefuse::class, $result);
        self::assertSame(401, $result->status);
    }

    public function testNamesTheTeam(): void
    {
        $auth = $this->hostedAuth();
        [$session] = $auth->sessions->fresh($this->browse('GET', '/', [self::OWN => 'live']));
        self::assertNotNull($session);

        try {
            $auth->sessions->switchTeam($session, new ZitadelTeamId('acme'));
            self::fail('The team was switched.');
        } catch (ZitadelLoginRequiredException $e) {
            self::assertSame('/login?next=%2F&team_id=acme', $e->loginUrl?->toRawString());
        }
    }

    public function testHasNoReadsWithoutOne(): void
    {
        $auth = $this->hostedAuth();
        $request = $this->browse('GET', '/', [self::OWN => 'live']);
        [$session] = $auth->sessions->fresh($request);

        self::assertNull($auth->me($request));
        self::assertNotNull($auth->me($request->withAttribute(ZitadelUserSession::class, $session)));
        self::assertNull($this->auth()->me($request->withAttribute(ZitadelUserSession::class, $session)));
    }
}
