<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel\Tests;

use GuzzleHttp\Psr7\Response;
use Illuminate\Auth\Middleware\Authenticate;
use Illuminate\Contracts\Config\Repository;
use Illuminate\Contracts\Encryption\Encrypter;
use Illuminate\Contracts\Foundation\Application;
use Illuminate\Cookie\Middleware\EncryptCookies;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\Auth;
use Illuminate\Support\Facades\Gate;
use Illuminate\Support\Facades\Route;
use Illuminate\Support\ServiceProvider;
use Orchestra\Testbench\Attributes\DefineEnvironment;
use Orchestra\Testbench\TestCase;
use PHPUnit\Framework\Attributes\DataProvider;
use Psr\Http\Message\RequestInterface;
use Psr\Http\Message\ResponseInterface;
use Symfony\Component\HttpKernel\Exception\HttpException;
use Zitadel\Auth\Authorize\ZitadelAuthorizeStepInterface;
use Zitadel\Auth\Config\ZitadelSignInOptions;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Failure\ZitadelWebhookInvalidException;
use Zitadel\Auth\Grant\ZitadelTokenSet;
use Zitadel\Auth\Guard\ZitadelGuardInterface;
use Zitadel\Auth\Guard\ZitadelRefuse;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Laravel\Auth\ZitadelSessionGuard;
use Zitadel\Auth\Laravel\Auth\ZitadelUser;
use Zitadel\Auth\Laravel\Http\Middleware\ZitadelRequire;
use Zitadel\Auth\Laravel\Port\ZitadelLaravelCache;
use Zitadel\Auth\Laravel\Port\ZitadelLaravelLocker;
use Zitadel\Auth\Laravel\Port\ZitadelLaravelSessionStore;
use Zitadel\Auth\Laravel\ZitadelRequestAdapter;
use Zitadel\Auth\Laravel\ZitadelServiceProvider;
use Zitadel\Auth\Login\ZitadelLoginHookInterface;
use Zitadel\Auth\Logout\ZitadelLogoutReceiverInterface;
use Zitadel\Auth\Permission\ZitadelDeciderInterface;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelFileLocker;
use Zitadel\Auth\Port\ZitadelLockerInterface;
use Zitadel\Auth\Proof\ZitadelProofSenderInterface;
use Zitadel\Auth\Proof\ZitadelReplayGuard;
use Zitadel\Auth\Resource\ZitadelProtectedResource;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Session\ZitadelUserSessionStoreInterface;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Testkit\ZitadelScriptedTransport;
use Zitadel\Auth\Webhook\ZitadelWebhookVerifier;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

final class ZitadelServiceProviderTest extends TestCase
{
    #[\Override]
    protected function getPackageProviders($app): array
    {
        return [ZitadelServiceProvider::class];
    }

    #[\Override]
    protected function defineEnvironment($app): void
    {
        config()->set('app.key', 'base64:' . base64_encode(str_repeat('k', 32)));
        config()->set('zitadel.resources', ['orders' => ['url' => 'https://api.example.com/orders', 'scopes' => ['orders:read']]]);
    }

    public function testBootsWithoutSettingsAndResolvesNothing(): void
    {
        self::assertFalse(app()->resolved(ZitadelAuth::class));
    }

    public function testChecksTheSettingsAtTheFirstUse(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);
        $this->expectExceptionMessage('ZITADEL_ISSUER');
        app(ZitadelAuth::class);
    }

    public function testRefusesASetButEmptyClientSecret(): void
    {
        $this->settings(['client_secret' => '']);

        $this->expectExceptionMessage('ZITADEL_CLIENT_SECRET');
        app(ZitadelAuth::class);
    }

    public function testRefusesAValueThatIsNotScalar(): void
    {
        $this->settings(['secret' => ['a']]);

        $this->expectExceptionMessage('ZITADEL_SECRET');
        app(ZitadelAuth::class);
    }

    public function testRefusesAClientThatIsNotPsr18(): void
    {
        $this->settings();
        app()->instance('zitadel.client', new \stdClass());

        $this->expectExceptionMessage('zitadel.client');
        app(ZitadelAuth::class);
    }

    public function testUsesTheCacheAndLocksOfLaravel(): void
    {
        $this->settings();

        $auth = app(ZitadelAuth::class);

        self::assertInstanceOf(ZitadelLaravelCache::class, $auth->services->cache);
        self::assertInstanceOf(ZitadelLaravelLocker::class, $auth->services->locker);
        self::assertSame($auth, app(ZitadelAuth::class));
    }

    public function testKeepsThePartsThatTheApplicationBinds(): void
    {
        $this->settings();
        $cache = self::createStub(ZitadelCacheInterface::class);
        $locker = new ZitadelFileLocker();
        app()->instance(ZitadelCacheInterface::class, $cache);
        app()->instance(ZitadelLockerInterface::class, $locker);
        app()->instance(ZitadelAuthOptions::class, new ZitadelAuthOptions(mfaAcrValues: ['otp'], dpop: $key = DpopKeys::es256()));
        config()->set('zitadel.default_return_to', '/home');

        $auth = app(ZitadelAuth::class);

        self::assertSame($cache, $auth->services->cache);
        self::assertSame($locker, $auth->services->locker);
        self::assertSame('/home', $auth->config->defaultReturnTo);
        self::assertSame(['otp'], $auth->options->mfaAcrValues);
        self::assertSame($key, $auth->options->dpop);
        self::assertNull($auth->options->sessionSource);
    }

    public function testKeepsSessionsInABoundStore(): void
    {
        $this->settings();
        app()->singleton(ZitadelUserSessionStoreInterface::class, ZitadelLaravelSessionStore::class);

        self::assertInstanceOf(\Zitadel\Auth\Session\ZitadelStoredSession::class, app(ZitadelAuth::class)->options->sessionSource);
    }

    /** @return iterable<string, array{string}> */
    public static function cookies(): iterable
    {
        foreach (['', '__Host-'] as $prefix) {
            foreach (['zitadel-session', 'zitadel-session.1', 'zitadel-session.9', 'zitadel-session_9', 'zitadel-attempt', 'zitadel-logout'] as $name) {
                yield $prefix . $name => [$prefix . $name];
            }
        }
    }

    #[DataProvider('cookies')]
    public function testLeavesTheCookiesOfTheLibraryUnencrypted(string $name): void
    {
        self::assertTrue(new EncryptCookies(app(Encrypter::class))->isDisabled($name));
    }

    /** @return iterable<string, array{string, string}> */
    public static function routes(): iterable
    {
        yield 'login' => ['zitadel.login', 'auth/login'];
        yield 'callback' => ['zitadel.callback', 'auth/callback'];
        yield 'logout' => ['zitadel.logout', 'auth/logout'];
        yield 'logout return' => ['zitadel.logout.callback', 'auth/logout/callback'];
        yield 'back-channel logout' => ['zitadel.backchannel-logout', 'auth/backchannel-logout'];
        yield 'proxy' => ['zitadel.proxy', '__nextgen/{path}'];
    }

    #[DataProvider('routes')]
    public function testRegistersTheRoutesOfTheLibrary(string $name, string $uri): void
    {
        self::assertSame($uri, Route::getRoutes()->getByName($name)?->uri());
    }

    public function testRunsNoCsrfCheckForTheCallsOfServers(): void
    {
        foreach (['zitadel.backchannel-logout', 'zitadel.proxy'] as $name) {
            self::assertSame([], Route::getRoutes()->getByName($name)?->gatherMiddleware());
        }
        self::assertSame(['web'], Route::getRoutes()->getByName('zitadel.logout')?->gatherMiddleware());
    }

    /** @return iterable<string, array{mixed, string}> */
    public static function callbacks(): iterable
    {
        yield 'none' => [null, '/auth/callback'];
        yield 'the usual one' => ['https://app.example.com/auth/callback', '/auth/callback'];
        yield 'an own path' => ['https://app.example.com/oidc/done/', '/oidc/done'];
        yield 'no path' => ['https://app.example.com', '/auth/callback'];
    }

    #[DataProvider('callbacks')]
    public function testTakesTheCallbackPathFromTheRedirectAddress(mixed $redirectUrl, string $path): void
    {
        self::assertSame($path, ZitadelServiceProvider::callbackPath($redirectUrl));
        // The other routes are next to the callback.
        $base = substr($path, 0, (int) strrpos($path, '/') + 1);
        self::assertSame($base . 'login', ZitadelServiceProvider::routePath($redirectUrl, 'login'));
    }

    public function testRegistersTheGuardDriver(): void
    {
        $this->settings();

        self::assertInstanceOf(ZitadelSessionGuard::class, Auth::guard('zitadel'));
    }

    public function testSendsAGuestOfTheGuardToTheLogin(): void
    {
        $this->settings();
        Route::get('/account', static fn(): string => 'ok')->middleware(Authenticate::class . ':zitadel');

        $this->get('/account')->assertRedirect('/auth/login?return_to=%2Faccount');
    }

    public function testOffersTheSettingsAndRoutesToPublish(): void
    {
        foreach (['zitadel-config', 'zitadel-routes'] as $tag) {
            self::assertCount(1, ServiceProvider::pathsToPublish(ZitadelServiceProvider::class, $tag));
        }
    }

    public function testKeepsOnlyValuesThatConfigCacheCanWrite(): void
    {
        $config = require __DIR__ . '/../config/zitadel.php';

        self::assertIsArray($config);
        array_walk_recursive($config, static function (mixed $value): void {
            self::assertTrue($value === null || is_scalar($value));
        });
    }

    /** @param array<string, mixed> $more */
    private function settings(array $more = []): void
    {
        config()->set('zitadel', [
            'issuer' => 'https://issuer.example.com',
            'client_id' => 'app',
            'redirect_url' => 'https://app.example.com/auth/callback',
            'secret' => str_repeat('s', 32),
            'session_idle' => 3600,
            'session_max' => 7200,
            ...$more,
        ]);
    }

    public function testRemembersSignedMessagesInTheNamedStore(): void
    {
        $this->settings(['replay_store' => 'file']);
        $value = bin2hex(random_bytes(8));

        self::assertTrue(app(ZitadelReplayGuard::class)->first('signature', $value, 60));
        self::assertFalse(app(ZitadelReplayGuard::class)->first('signature', $value, 60));
    }

    public function testAcceptsAWebhookCallOnce(): void
    {
        $this->settings(['webhook' => ['signing_key' => 'key', 'tolerance' => 300]]);
        $time = (string) time();
        $body = '{"n":"' . bin2hex(random_bytes(4)) . '"}';
        $call = Request::create('/webhooks', 'POST', server: [
            'HTTP_ZITADEL_SIGNATURE' => 't=' . $time . ',v1=' . hash_hmac('sha256', $time . '.' . $body, 'key'),
        ], content: $body);
        $psr = app(ZitadelRequestAdapter::class)->toPsrWithBody($call);

        self::assertSame($body, app(ZitadelWebhookVerifier::class)->verify($psr));
        $this->expectException(ZitadelWebhookInvalidException::class);
        app(ZitadelWebhookVerifier::class)->verify($psr);
    }

    public function testRefusesAnUnknownReplayStore(): void
    {
        $this->settings(['replay_store' => 'nowhere']);
        $this->expectExceptionMessage('nowhere');

        app(ZitadelReplayGuard::class);
    }

    public function testRefusesAnEmptyWebhookKey(): void
    {
        $this->settings(['webhook' => ['signing_key' => '']]);
        $this->expectExceptionMessage('webhook.signing_key');

        app(ZitadelWebhookVerifier::class);
    }

    public function testBuildsTheProtectedApisOfTheSettings(): void
    {
        $this->settings(['resources' => ['orders' => ['url' => 'https://api.example.com/orders', 'scopes' => ['orders:read']]]]);
        app()->instance('zitadel.client', new \Zitadel\Auth\Testkit\ZitadelFakeIssuer(new \GuzzleHttp\Psr7\HttpFactory(), new \GuzzleHttp\Psr7\HttpFactory(), 'https://issuer.example.com'));

        $this->get('/.well-known/oauth-protected-resource/orders')->assertOk()->assertJsonPath('resource', 'https://api.example.com/orders');
        $this->get('/.well-known/oauth-protected-resource/nothing')->assertNotFound();
        \Illuminate\Support\Facades\Route::get('/api', static fn(): string => 'ok')->middleware(\Zitadel\Auth\Laravel\Http\Middleware\ZitadelRequire::api('orders'));
        $this->getJson('/api')->assertUnauthorized();
        $resource = app('zitadel.resource.orders');

        self::assertInstanceOf(ZitadelProtectedResource::class, $resource);
        self::assertSame('https://api.example.com/.well-known/oauth-protected-resource/orders', $resource->metadataUrl);
    }

    public function testAsksAnAuthZenServerWhenOneIsNamed(): void
    {
        $this->settings(['authzen' => ['endpoint' => 'https://pdp.example.com']]);

        self::assertNotNull(app(ZitadelAuth::class)->options->decider);
    }

    public function testRunsTheTaggedLoginHooksAndSteps(): void
    {
        $this->settings();
        $step = self::createStub(ZitadelAuthorizeStepInterface::class);
        $hook = self::createStub(ZitadelLoginHookInterface::class);
        app()->instance('own.step', $step);
        app()->instance('own.hook', $hook);
        app()->tag(['own.step'], 'zitadel.authorize_step');
        app()->tag(['own.hook'], 'zitadel.login_hook');

        $options = app(ZitadelAuth::class)->options;

        self::assertContains($step, $options->authorizeSteps);
        self::assertContains($hook, $options->loginHooks);
    }

    public function testGivesTheCallerToTheCodeThatAsksForIt(): void
    {
        $principal = new ZitadelPrincipal(ZitadelPrincipalKind::User, new ZitadelUserId('u'), new ZitadelClaims([]), team: new ZitadelTeamId('t'), roles: ['admin' => ['t']], scopes: [new ZitadelScope('read')]);
        $this->settings();
        request()->attributes->set(ZitadelPrincipal::class, $principal);
        $user = new ZitadelUser($principal);

        self::assertSame($principal, app(ZitadelPrincipal::class));
        self::assertTrue(Gate::forUser($user)->allows('zitadel.role:admin'));
        // Another user than the caller gets no answer about the caller.
        self::assertFalse(Gate::forUser(new \Illuminate\Foundation\Auth\User())->allows('zitadel.role:admin'));
        self::assertTrue(Gate::forUser($user)->allows('zitadel.role:admin', 't'));
        self::assertFalse(Gate::forUser($user)->allows('zitadel.role:admin', 'other'));
        self::assertTrue(Gate::forUser($user)->allows('zitadel.scope:read'));
        self::assertFalse(Gate::forUser($user)->allows('zitadel.scope:write'));
        self::assertTrue(Gate::forUser($user)->allows('zitadel.no_actor'));
        self::assertFalse(Gate::forUser($user)->allows('zitadel.mfa'));
        config()->set('zitadel.assurances', ['strong' => ['mfa' => true]]);
        self::assertFalse(Gate::forUser($user)->allows('zitadel.step_up:strong'));

        // The session of a write from another site gives no caller.
        request()->attributes->set(ZitadelUserSession::class, new ZitadelUserSession(
            id: new ZitadelSessionId('s'),
            userId: $principal->id,
            tokens: new ZitadelTokenSet(new ZitadelAccessToken('t'), null),
            createdAt: time(),
            lastUsed: time(),
            clock: new ZitadelFixedClock(time()),
        ));
        request()->setMethod('POST');
        request()->headers->set('Sec-Fetch-Site', 'cross-site');
        self::assertNull(app(ZitadelPrincipal::class));
        self::assertNull(self::bound(ZitadelUserSession::class));
    }

    public function testRefusesAGateQuestionAboutAnotherUserOfTheDefaultGuard(): void
    {
        $principal = self::principal();
        $this->settings();
        request()->attributes->set(ZitadelPrincipal::class, $principal);
        $local = new \Illuminate\Foundation\Auth\User();
        Auth::guard('web')->setUser($local);

        self::assertFalse(Gate::forUser($local)->allows('zitadel.role:admin'));
    }

    public function testAnswersForTheUserModelOfTheZitadelGuard(): void
    {
        $principal = self::principal();
        $this->settings();
        request()->attributes->set(ZitadelPrincipal::class, $principal);
        $own = new \Illuminate\Foundation\Auth\User();
        Auth::guard('zitadel')->setUser($own);
        // The guard keeps a user that was set for this caller.

        self::assertSame('web', Auth::getDefaultDriver());
        self::assertTrue(Gate::forUser($own)->allows('zitadel.role:admin'));
    }

    public function testRefusesAnActionWithoutADecider(): void
    {
        $this->settings();
        $this->expectException(ZitadelConfigInvalidException::class);

        Gate::forUser(new ZitadelUser(self::principal()))->allows('zitadel.action:delete');
    }

    public function testAnswers503WhenTheDecisionPointFails(): void
    {
        $decider = self::createStub(ZitadelDeciderInterface::class);
        $decider->method('decide')->willThrowException(new ZitadelServerUnavailableException('down'));
        app()->instance(ZitadelDeciderInterface::class, $decider);
        $this->settings();

        try {
            Gate::forUser(new ZitadelUser(self::principal()))->allows('zitadel.action:delete');
            self::fail('The question was answered.');
        } catch (HttpException $e) {
            self::assertSame(503, $e->getStatusCode());
            self::assertSame('5', $e->getHeaders()['Retry-After'] ?? null);
        }
    }

    public function testKeepsTheOptionsOfTheApplication(): void
    {
        $this->settings();
        $sender = self::createStub(ZitadelProofSenderInterface::class);
        $receiver = self::createStub(ZitadelLogoutReceiverInterface::class);
        $guard = self::createStub(ZitadelGuardInterface::class);
        app()->instance(ZitadelAuthOptions::class, new ZitadelAuthOptions(
            proofSender: $sender,
            logoutReceivers: ['own' => $receiver],
            defaultGuard: $guard,
        ));

        $options = app(ZitadelAuth::class)->options;

        self::assertSame($sender, $options->proofSender);
        self::assertSame(['own' => $receiver], $options->logoutReceivers);
        self::assertSame($guard, $options->defaultGuard);
    }

    public function testUsesAReplacedProtectedApi(): void
    {
        $this->settings(['resources' => ['orders' => ['url' => 'https://api.example.com/orders']]]);
        $own = self::createStub(ZitadelGuardInterface::class);
        $own->method('decide')->willReturn(new ZitadelRefuse(418, ZitadelErrorCode::PermissionMissing));
        app()->instance('zitadel.resource.orders', $own);
        \Illuminate\Support\Facades\Route::get('/api', static fn(): string => 'ok')->middleware(\Zitadel\Auth\Laravel\Http\Middleware\ZitadelRequire::api('orders'));

        $this->getJson('/api')->assertStatus(418);
    }

    private static function principal(): ZitadelPrincipal
    {
        return new ZitadelPrincipal(ZitadelPrincipalKind::User, new ZitadelUserId('u'), new ZitadelClaims([]), team: new ZitadelTeamId('t'), roles: ['admin' => ['t']]);
    }

    /** @param array<string, mixed> $settings */
    #[DataProvider('weakAssurances')]
    public function testRefusesAnAssuranceThatWouldNotAsk(array $settings): void
    {
        $this->settings(['assurances' => ['strong' => $settings]]);
        $this->expectException(ZitadelConfigInvalidException::class);

        Gate::forUser(new ZitadelUser(self::principal()))->allows('zitadel.step_up:strong');
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function weakAssurances(): iterable
    {
        yield 'another spelling' => [['maxAge' => 300]];
        yield 'an age as text' => [['max_age' => '300']];
        yield 'mfa as text' => [['mfa' => '1']];
        yield 'one acr as text' => [['mfa' => true, 'acr' => 'x']];
        yield 'an unknown key beside a good one' => [['mfa' => true, 'maxage' => 300]];
        yield 'nothing' => [[]];
    }

    /** @param array<string, mixed> $settings */
    #[DataProvider('weakResources')]
    public function testRefusesAResourceThatWouldAskLess(array $settings): void
    {
        $this->settings(['resources' => ['orders' => ['url' => 'https://api.example.com', ...$settings]]]);
        $this->expectException(ZitadelConfigInvalidException::class);

        ZitadelServiceProvider::resource(app(), 'orders');
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function weakResources(): iterable
    {
        yield 'another spelling' => [['role' => ['admin']]];
        yield 'a number as a role' => [['roles' => [1]]];
        yield 'remote as text' => [['remote' => '1']];
    }

    public function testAGuestOfTheHostedModeGoesToTheLoginPage(): void
    {
        $this->hosted();
        Route::get('/orders', static fn(): string => 'orders')->middleware('web', Authenticate::class . ':zitadel');
        Route::get('/reports', static fn(): string => 'reports')->middleware(ZitadelRequire::login(new ZitadelSignInOptions(teamId: 'acme')));

        $this->get('/orders')->assertRedirect('/login?next=%2Forders');
        $this->get('/reports')->assertRedirect('/login?next=%2Freports&team_id=acme');
    }

    public function testAnswers503OnTheLoginPageWhenZitadelFails(): void
    {
        $this->hosted(500);
        Route::get('/orders', static fn(): string => 'orders')->middleware('web', Authenticate::class . ':zitadel');

        $this->disableCookieEncryption()->withUnencryptedCookie('zitadel_session_abc', 'tok');
        $this->get('/orders')->assertStatus(503);
    }

    public function testASessionOfTheHostedModeIsTheUser(): void
    {
        $server = $this->hosted();
        Route::get('/me', static fn(): string => (string) Auth::guard('zitadel')->id())->middleware(ZitadelRequire::login());
        Route::get('/login', static fn(): string => 'login')->middleware(ZitadelRequire::signedOut('/me'));

        $this->disableCookieEncryption()->withUnencryptedCookie('zitadel_session_abc', 'tok');
        $this->get('/me')->assertOk()->assertContent('ada');
        $this->get('/login')->assertRedirect('/me');
        self::assertCount(2, $server->requests);
    }

    public function testTheHostedModeProxiesAndLogsOut(): void
    {
        $server = $this->hosted();
        $this->disableCookieEncryption()->withUnencryptedCookie('zitadel_session_abc', 'tok');

        $this->get('/.well-known/oauth-authorization-server/__nextgen/oauth/abc')->assertOk();
        $this->get('/auth/login')->assertNotFound();
        $this->post('/auth/logout')->assertStatus(303)->assertHeader('Location', '/');
        self::assertContains('DELETE', array_map(static fn(RequestInterface $r): string => $r->getMethod(), $server->requests));
    }

    #[DefineEnvironment('anotherCallback')]
    public function testTheHostedModeLogsOutNextToAnotherCallback(): void
    {
        $server = $this->hosted();
        $this->disableCookieEncryption()->withUnencryptedCookie('zitadel_session_abc', 'tok');

        $this->post('/oidc/logout')->assertStatus(303);
        self::assertContains('DELETE', array_map(static fn(RequestInterface $r): string => $r->getMethod(), $server->requests));
    }

    protected function anotherCallback(Application $app): void
    {
        $app->make(Repository::class)->set('zitadel.redirect_url', 'http://localhost/oidc/done');
    }

    private function hosted(int $status = 200): ZitadelScriptedTransport
    {
        config()->set('zitadel.url', 'https://id.example.com');
        config()->set('zitadel.project_id', 'abc');
        config()->set('zitadel.project_secret', 'secret');
        $server = new ZitadelScriptedTransport(static fn(RequestInterface $r): ResponseInterface => new Response(
            $status,
            [],
            (string) json_encode(['session_id' => 's', 'project_id' => 'abc', 'user_id' => 'ada', 'csrf_token' => 'c']),
        ));
        app()->instance('zitadel.client', $server);
        // The settings were not there when the provider booted.
        EncryptCookies::except('zitadel_session_abc');

        return $server;
    }

    /** What the container gives, without the type that the class name promises. */
    private static function bound(string $id): mixed
    {
        return app($id);
    }
}
