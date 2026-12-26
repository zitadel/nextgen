<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel;

use GuzzleHttp\Client;
use GuzzleHttp\Psr7\HttpFactory;
use Illuminate\Auth\AuthManager;
use Illuminate\Auth\Events\Login;
use Illuminate\Contracts\Cache\Factory as CacheFactory;
use Illuminate\Contracts\Config\Repository;
use Illuminate\Contracts\Events\Dispatcher;
use Illuminate\Contracts\Foundation\Application;
use Illuminate\Contracts\Http\Kernel;
use Illuminate\Cookie\Middleware\EncryptCookies;
use Illuminate\Foundation\Application as FoundationApplication;
use Illuminate\Foundation\Http\Kernel as HttpKernel;
use Illuminate\Http\Request;
use Illuminate\Routing\UrlGenerator;
use Illuminate\Support\ServiceProvider;
use Psr\Http\Client\ClientInterface;
use Psr\Log\LoggerInterface;
use Psr\Log\NullLogger;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Laravel\Auth\ZitadelSessionGuard;
use Zitadel\Auth\Laravel\Auth\ZitadelUser;
use Zitadel\Auth\Laravel\Auth\ZitadelUserResolverInterface;
use Zitadel\Auth\Laravel\Console\ZitadelCheckCommand;
use Zitadel\Auth\Laravel\Http\Middleware\ZitadelSessionMiddleware;
use Zitadel\Auth\Laravel\Port\ZitadelLaravelCache;
use Zitadel\Auth\Laravel\Port\ZitadelLaravelLocker;
use Zitadel\Auth\Login\ZitadelLoginHookInterface;
use Zitadel\Auth\Middleware\ZitadelRouteHandler;
use Zitadel\Auth\Permission\ZitadelDeciderInterface;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelFileLocker;
use Zitadel\Auth\Port\ZitadelHttp;
use Zitadel\Auth\Port\ZitadelLockerInterface;
use Zitadel\Auth\Session\ZitadelHostedSession;
use Zitadel\Auth\Session\ZitadelStoredSession;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Session\ZitadelUserSessionSourceInterface;
use Zitadel\Auth\Session\ZitadelUserSessionStoreInterface;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

/**
 * Connects the library to Laravel. Nothing reads the settings before the first use of
 * `ZitadelAuth`, so Artisan commands work without them.
 *
 * An application replaces a part by binding its interface: the cache, the locker, the user
 * resolver, the session source or store, the decider, or all of `ZitadelAuthOptions`. The PSR-18
 * client is bound as `zitadel.client`.
 */
final class ZitadelServiceProvider extends ServiceProvider
{
    private const int TIMEOUT_SECONDS = 10;

    /** The path of the callback route, from the redirect address. */
    public static function callbackPath(mixed $redirectUrl): string
    {
        $uri = is_string($redirectUrl) ? \Uri\Rfc3986\Uri::parse($redirectUrl) : null;
        $path = rtrim($uri?->getRawPath() ?? '', '/');

        return $path === '' ? '/auth/callback' : $path;
    }

    #[\Override]
    public function register(): void
    {
        $this->mergeConfigFrom(__DIR__ . '/../config/zitadel.php', 'zitadel');
        $this->app->singletonIf('zitadel.client', static fn(): ClientInterface => new Client([
            'timeout' => self::TIMEOUT_SECONDS,
            'connect_timeout' => self::TIMEOUT_SECONDS,
            'http_errors' => false,
            'allow_redirects' => false,
        ]));
        $this->app->singletonIf(ZitadelCacheInterface::class, static fn(Application $app): ZitadelCacheInterface
            => new ZitadelLaravelCache($app->make(CacheFactory::class)->store()));
        $this->app->singletonIf(ZitadelLockerInterface::class, static fn(Application $app): ZitadelLockerInterface
            => new ZitadelLaravelLocker($app->make(CacheFactory::class)->store()));
        $this->app->singletonIf(ZitadelUserResolverInterface::class, static fn(): ZitadelUserResolverInterface
            => new class implements ZitadelUserResolverInterface {
                #[\Override]
                public function resolve(ZitadelPrincipal $principal): ZitadelUser
                {
                    return new ZitadelUser($principal);
                }
            });
        $this->app->singleton(ZitadelAuth::class, $this->build(...));
    }

    public function boot(): void
    {
        $this->publishes([__DIR__ . '/../config/zitadel.php' => $this->app->configPath('zitadel.php')], 'zitadel-config');
        $published = $this->app->basePath('routes/zitadel.php');
        $this->publishes([__DIR__ . '/../routes/zitadel.php' => $published], 'zitadel-routes');
        $this->loadRoutesFrom(is_file($published) ? $published : __DIR__ . '/../routes/zitadel.php');
        if ($this->app->runningInConsole()) {
            $this->commands([ZitadelCheckCommand::class]);
        }
        // The cookies are already encrypted, and the other libraries must be able to read them.
        EncryptCookies::except(self::cookieNames());
        $this->callAfterResolving(Kernel::class, static function (Kernel $kernel): void {
            if ($kernel instanceof HttpKernel) {
                $kernel->pushMiddleware(ZitadelSessionMiddleware::class);
            }
        });
        $this->registerGuard();
        $this->registerLoginRoute();
    }

    /** `auth:zitadel` sends a guest to the route `login`, which most applications do not have. */
    private function registerLoginRoute(): void
    {
        $this->callAfterResolving('url', function (UrlGenerator $url): void {
            $url->resolveMissingNamedRoutesUsing(static function (string $name): ?string {
                if ($name !== 'login') {
                    return null;
                }
                $request = request();
                $return = $request->isMethod('GET') ? '?return_to=' . rawurlencode($request->getRequestUri()) : '';

                return ZitadelRouteHandler::LOGIN . $return;
            });
        });
    }

    private function registerGuard(): void
    {
        $config = $this->app->make(Repository::class);
        if ($config->get('auth.guards.zitadel') === null) {
            $config->set('auth.guards.zitadel', ['driver' => 'zitadel']);
        }
        $this->callAfterResolving('auth', function (AuthManager $auth): void {
            $auth->extend('zitadel', function (FoundationApplication $app): ZitadelSessionGuard {
                $guard = new ZitadelSessionGuard(
                    $app->make(ZitadelAuth::class),
                    $app->make(ZitadelUserResolverInterface::class),
                    $app->make(ZitadelRequestAdapter::class),
                    $app->make(Request::class),
                );
                $app->refresh('request', $guard, 'setRequest');

                return $guard;
            });
        });
    }

    /** @return list<string> */
    private static function cookieNames(): array
    {
        $names = ['zitadel-session', 'zitadel-attempt', 'zitadel-logout'];
        foreach (range(1, 9) as $chunk) {
            // PHP turns the dot of a cookie name into an underscore when it reads it.
            array_push($names, 'zitadel-session.' . $chunk, 'zitadel-session_' . $chunk);
        }

        return [...$names, ...array_map(static fn(string $name): string => '__Host-' . $name, $names)];
    }

    private function build(Application $app): ZitadelAuth
    {
        $config = $this->config($app->make(Repository::class)->get('zitadel'));
        $client = $app->make('zitadel.client');
        if (!$client instanceof ClientInterface) {
            throw new ZitadelConfigInvalidException('zitadel.client', 'is not a PSR-18 client');
        }

        return new ZitadelAuth(
            $config,
            ZitadelHttp::from($client, new HttpFactory()),
            $app->make(ZitadelCacheInterface::class),
            $this->options($app, $config),
        );
    }

    private function config(mixed $settings): ZitadelAuthConfig
    {
        $values = is_array($settings) ? $settings : [];
        $scopes = $values['scopes'] ?? '';
        $returnTo = $values['default_return_to'] ?? '/';
        $leeway = $values['leeway'] ?? null;
        if (!is_string($scopes) || !is_string($returnTo)) {
            throw new ZitadelConfigInvalidException('scopes', 'and `default_return_to` must be texts');
        }
        $seconds = $leeway === null ? null : (is_scalar($leeway) ? (string) $leeway : '');
        if ($seconds !== null && preg_match('/^[0-9]{1,9}$/D', $seconds) !== 1) {
            throw new ZitadelConfigInvalidException('leeway', 'must be a number of whole seconds');
        }

        return ZitadelAuthConfig::fromEnv(
            $this->environment($settings),
            array_map(static fn(string $s): ZitadelScope => new ZitadelScope($s), preg_split('/\s+/', $scopes, -1, PREG_SPLIT_NO_EMPTY) ?: []),
            $returnTo,
            $seconds === null ? null : new \DateInterval('PT' . $seconds . 'S'),
        );
    }

    /**
     * The settings under their environment names, so that a refusal names the variable.
     *
     * @return array<string, string>
     */
    private function environment(mixed $settings): array
    {
        $names = [
            'issuer' => 'ZITADEL_ISSUER',
            'client_id' => 'ZITADEL_CLIENT_ID',
            'client_secret' => 'ZITADEL_CLIENT_SECRET',
            'redirect_url' => 'ZITADEL_REDIRECT_URL',
            'secret' => 'ZITADEL_SECRET',
            'session_idle' => 'ZITADEL_SESSION_IDLE',
            'session_max' => 'ZITADEL_SESSION_MAX',
        ];
        $env = [];
        foreach ($names as $key => $name) {
            $value = is_array($settings) ? ($settings[$key] ?? null) : null;
            if ($value === null) {
                continue;
            }
            $env[$name] = is_scalar($value) ? (string) $value : throw new ZitadelConfigInvalidException($name, 'must be a text or a number');
        }

        return $env;
    }

    private function options(Application $app, ZitadelAuthConfig $config): ZitadelAuthOptions
    {
        $base = $app->bound(ZitadelAuthOptions::class) ? $app->make(ZitadelAuthOptions::class) : new ZitadelAuthOptions();
        $source = $base->sessionSource ?? $this->sessionSource($app, $config, $base);
        if ($source instanceof ZitadelHostedSession) {
            $secure = $config->redirectUrl?->getScheme() === 'https';
            EncryptCookies::except($source->forServer($config->issuer, $secure)->cookieName);
        }

        return new ZitadelAuthOptions(
            sessionSource: $source,
            credential: $base->credential,
            locker: $base->locker instanceof ZitadelFileLocker ? $app->make(ZitadelLockerInterface::class) : $base->locker,
            clock: $base->clock,
            random: $base->random,
            logger: $base->logger instanceof NullLogger ? $app->make(LoggerInterface::class) : $base->logger,
            dialect: $base->dialect,
            decider: $base->decider
                ?? ($app->bound(ZitadelDeciderInterface::class) ? $app->make(ZitadelDeciderInterface::class) : null),
            algorithms: $base->algorithms,
            authorizeSteps: $base->authorizeSteps,
            loginHooks: [...$base->loginHooks, $this->loginHook($app, $base)],
            mfaAcrValues: $base->mfaAcrValues,
            allowedPrivateHosts: $base->allowedPrivateHosts,
            tokenVerifier: $base->tokenVerifier,
            serverMetadata: $base->serverMetadata,
        );
    }

    /** A bound source, or a stored session over a bound store. Else the library uses its cookie. */
    private function sessionSource(Application $app, ZitadelAuthConfig $config, ZitadelAuthOptions $options): ?ZitadelUserSessionSourceInterface
    {
        if ($app->bound(ZitadelUserSessionSourceInterface::class)) {
            return $app->make(ZitadelUserSessionSourceInterface::class);
        }
        if (!$app->bound(ZitadelUserSessionStoreInterface::class) || $config->redirectUrl === null || $config->lifetime === null) {
            return null;
        }

        return new ZitadelStoredSession(
            $app->make(ZitadelUserSessionStoreInterface::class),
            new ZitadelSealer($config->secrets),
            $config->lifetime,
            $options->clock,
            $config->redirectUrl->getScheme() === 'https',
        );
    }

    /** Creates the user of the application at login and tells the listeners of Laravel. */
    private function loginHook(Application $app, ZitadelAuthOptions $options): ZitadelLoginHookInterface
    {
        return new class ($app, $options) implements ZitadelLoginHookInterface {
            public function __construct(private readonly Application $app, private readonly ZitadelAuthOptions $options) {}

            #[\Override]
            public function afterLogin(ZitadelUserSession $session): ZitadelUserSession
            {
                $user = $this->app->make(ZitadelUserResolverInterface::class)
                    ->resolve($session->principal($this->options->dialect));
                $this->app->make(Dispatcher::class)->dispatch(new Login('zitadel', $user, false));

                return $session;
            }
        };
    }
}
