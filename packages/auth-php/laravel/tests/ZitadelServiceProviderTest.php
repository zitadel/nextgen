<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel\Tests;

use Illuminate\Auth\Middleware\Authenticate;
use Illuminate\Contracts\Encryption\Encrypter;
use Illuminate\Cookie\Middleware\EncryptCookies;
use Illuminate\Support\Facades\Auth;
use Illuminate\Support\Facades\Route;
use Illuminate\Support\ServiceProvider;
use Orchestra\Testbench\TestCase;
use PHPUnit\Framework\Attributes\DataProvider;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Laravel\Auth\ZitadelSessionGuard;
use Zitadel\Auth\Laravel\Port\ZitadelLaravelCache;
use Zitadel\Auth\Laravel\Port\ZitadelLaravelLocker;
use Zitadel\Auth\Laravel\Port\ZitadelLaravelSessionStore;
use Zitadel\Auth\Laravel\ZitadelServiceProvider;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelFileLocker;
use Zitadel\Auth\Port\ZitadelLockerInterface;
use Zitadel\Auth\Session\ZitadelUserSessionStoreInterface;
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
        app()->instance(ZitadelAuthOptions::class, new ZitadelAuthOptions(mfaAcrValues: ['otp']));
        config()->set('zitadel.default_return_to', '/home');

        $auth = app(ZitadelAuth::class);

        self::assertSame($cache, $auth->services->cache);
        self::assertSame($locker, $auth->services->locker);
        self::assertSame('/home', $auth->config->defaultReturnTo);
        self::assertSame(['otp'], $auth->options->mfaAcrValues);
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
        foreach ($config as $value) {
            self::assertTrue($value === null || is_scalar($value));
        }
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
}
