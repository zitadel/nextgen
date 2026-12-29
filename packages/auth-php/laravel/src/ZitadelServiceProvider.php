<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel;

use GuzzleHttp\Client;
use GuzzleHttp\Psr7\HttpFactory;
use GuzzleHttp\Psr7\ServerRequest;
use Illuminate\Auth\AuthManager;
use Illuminate\Auth\Events\Login;
use Illuminate\Contracts\Auth\Access\Gate as GateContract;
use Illuminate\Contracts\Auth\Authenticatable;
use Illuminate\Contracts\Auth\Factory as AuthFactory;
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
use Mcp\Server\Capability\RegistryInterface;
use Psr\Http\Client\ClientInterface;
use Psr\Log\LoggerInterface;
use Psr\Log\NullLogger;
use Symfony\Component\HttpKernel\Exception\HttpException;
use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\Authorize\ZitadelAuthorizeStepInterface;
use Zitadel\Auth\Authzen\ZitadelAuthZenDecider;
use Zitadel\Auth\Authzen\ZitadelIdEncoding;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Config\ZitadelSignInOptions;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelTemporaryException;
use Zitadel\Auth\Guard\ZitadelProceed;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelProjectId;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Internal\CrossSite;
use Zitadel\Auth\Jose\ZitadelDecrypterInterface;
use Zitadel\Auth\Laravel\Auth\ZitadelSessionGuard;
use Zitadel\Auth\Laravel\Auth\ZitadelUser;
use Zitadel\Auth\Laravel\Auth\ZitadelUserResolverInterface;
use Zitadel\Auth\Laravel\Console\ZitadelCheckCommand;
use Zitadel\Auth\Laravel\Http\Middleware\ZitadelSessionMiddleware;
use Zitadel\Auth\Laravel\Mcp\ZitadelMcpEndpointFactory;
use Zitadel\Auth\Laravel\Port\ZitadelLaravelCache;
use Zitadel\Auth\Laravel\Port\ZitadelLaravelLocker;
use Zitadel\Auth\Login\ZitadelLogin;
use Zitadel\Auth\Login\ZitadelLoginHookInterface;
use Zitadel\Auth\Middleware\ZitadelRouteHandler;
use Zitadel\Auth\Permission\ZitadelAction;
use Zitadel\Auth\Permission\ZitadelDeciderInterface;
use Zitadel\Auth\Permission\ZitadelObjectRef;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelFileLocker;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Port\ZitadelLockerInterface;
use Zitadel\Auth\Proof\ZitadelProofCheckerInterface;
use Zitadel\Auth\Proof\ZitadelReplayGuard;
use Zitadel\Auth\Resource\ZitadelProtectedResource;
use Zitadel\Auth\Session\ZitadelHostedSession;
use Zitadel\Auth\Session\ZitadelSessions;
use Zitadel\Auth\Session\ZitadelStoredSession;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Session\ZitadelUserSessionSourceInterface;
use Zitadel\Auth\Session\ZitadelUserSessionStoreInterface;
use Zitadel\Auth\Webhook\ZitadelWebhookVerifier;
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

    /**
     * The path of the callback route, from the redirect address.
     *
     * @internal
     */
    public static function callbackPath(mixed $redirectUrl): string
    {
        $uri = is_string($redirectUrl) ? \Uri\Rfc3986\Uri::parse($redirectUrl) : null;
        $path = rtrim($uri?->getRawPath() ?? '', '/');

        return $path === '' ? '/auth/callback' : $path;
    }

    /**
     * The path of another route of the library, which is next to the callback.
     *
     * @internal
     */
    public static function routePath(mixed $redirectUrl, string $name): string
    {
        return ZitadelRouteHandler::base(self::callbackPath($redirectUrl)) . $name;
    }

    #[\Override]
    public function register(): void
    {
        $this->mergeConfigFrom(__DIR__ . '/../config/zitadel.php', 'zitadel');
        $this->app->singletonIf('zitadel.client', static fn(Application $app): ClientInterface => new Client([
            'timeout' => self::timeout($app->make(Repository::class)),
            'connect_timeout' => self::timeout($app->make(Repository::class)),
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
        $this->registerProtection();
    }

    /** The time limit of a call: the `proxy_timeout` in the hosted mode, which the client applies. */
    private static function timeout(Repository $config): int
    {
        if (!self::hostedSettings($config)) {
            return self::TIMEOUT_SECONDS;
        }
        $seconds = $config->get('zitadel.proxy_timeout');

        return is_numeric($seconds) && (int) $seconds > 0 ? (int) $seconds : ZitadelAuthConfig::DEFAULT_PROXY_TIMEOUT;
    }

    private static function hostedSettings(Repository $config): bool
    {
        $project = $config->get('zitadel.project_id');
        $client = $config->get('zitadel.client_id');

        return is_string($project) && $project !== '' && ($client === null || $client === '');
    }

    /**
     * The protected API of one entry of `zitadel.resources`.
     *
     * @internal
     */
    public static function resource(Application $app, string $name): ZitadelProtectedResource
    {
        $settings = $app->make(Repository::class)->get('zitadel.resources.' . $name);
        if (!is_array($settings)) {
            throw new ZitadelConfigInvalidException('zitadel.resources.' . $name, 'is not configured');
        }
        $auth = $app->make(ZitadelAuth::class);
        $key = 'zitadel.resources.' . $name;
        $known = ['url', 'audiences', 'roles', 'scopes', 'callers', 'proofs', 'remote', 'problem_details', 'token_type'];
        if (array_diff(array_keys($settings), $known) !== []) {
            throw new ZitadelConfigInvalidException($key, 'has a setting that does not exist');
        }
        foreach (['remote', 'problem_details'] as $flag) {
            if (!is_bool($settings[$flag] ?? false)) {
                throw new ZitadelConfigInvalidException($key . '.' . $flag, 'must be true or false');
            }
        }
        $texts = static fn(string $field): array => self::texts($settings[$field] ?? [], $key . '.' . $field);
        $url = $settings['url'] ?? null;
        $type = $settings['token_type'] ?? null;
        $callers = array_map(ZitadelPrincipalKind::from(...), $texts('callers'));
        $proofs = [];
        foreach ($texts('proofs') as $id) {
            $proof = $app->make($id);
            $proofs[] = $proof instanceof ZitadelProofCheckerInterface
                ? $proof
                : throw new ZitadelConfigInvalidException($id, 'is not a ZitadelProofCheckerInterface');
        }

        return $auth->resource(
            new ZitadelResourceUrl(is_string($url) ? $url : ''),
            audiences: array_map(static fn(string $a): ZitadelAudience => new ZitadelAudience($a), $texts('audiences')),
            roles: array_map(static fn(string $r): ZitadelRole => new ZitadelRole($r), $texts('roles')),
            scopes: array_map(static fn(string $s): ZitadelScope => new ZitadelScope($s), $texts('scopes')),
            callers: $callers === [] ? [ZitadelPrincipalKind::User] : $callers,
            verifier: ($settings['remote'] ?? false) === true ? $auth->verifiers->remote() : null,
            tokenType: is_string($type) ? $type : null,
            problemDetails: ($settings['problem_details'] ?? false) === true,
            proofs: $proofs,
        );
    }

    /**
     * `zitadel.resource.<name>` of the container, which an application can replace.
     *
     * @internal
     */
    public static function protectedApi(Application $app, string $name): object
    {
        $id = 'zitadel.resource.' . $name;

        $api = $app->bound($id) ? $app->make($id) : self::resource($app, $name);

        return is_object($api) ? $api : throw new ZitadelConfigInvalidException($id, 'is not an object');
    }

    /** Replay protection, webhooks, MCP servers and the caller of the request. */
    private function registerProtection(): void
    {
        $this->app->singletonIf(ZitadelReplayGuard::class, static function (Application $app): ZitadelReplayGuard {
            $store = $app->make(Repository::class)->get('zitadel.replay_store');

            return new ZitadelReplayGuard(is_string($store) && $store !== ''
                ? new ZitadelLaravelCache($app->make(CacheFactory::class)->store($store))
                : $app->make(ZitadelCacheInterface::class));
        });
        $this->app->singletonIf(ZitadelWebhookVerifier::class, static function (Application $app): ZitadelWebhookVerifier {
            $config = $app->make(Repository::class);
            $key = $config->get('zitadel.webhook.signing_key');
            if (!is_string($key) || $key === '') {
                throw new ZitadelConfigInvalidException('webhook.signing_key', 'is not set');
            }
            $tolerance = $config->get('zitadel.webhook.tolerance', 300);
            $store = $config->get('zitadel.replay_store');
            $auth = $app->make(ZitadelAuth::class);
            $decrypter = $app->bound(ZitadelDecrypterInterface::class) ? $app->make(ZitadelDecrypterInterface::class) : null;

            return new ZitadelWebhookVerifier(
                new ZitadelSecret($key),
                $auth->services->clock,
                is_string($store) && $store !== ''
                    ? new ZitadelLaravelCache($app->make(CacheFactory::class)->store($store))
                    : $auth->services->cache,
                is_int($tolerance) ? $tolerance : throw new ZitadelConfigInvalidException('webhook.tolerance', 'must be a number'),
                $decrypter,
                $decrypter === null ? null : $auth->keys,
            );
        });
        // The MCP parts need the optional package `mcp/sdk`.
        if (interface_exists(RegistryInterface::class)) {
            $this->app->singletonIf(ZitadelMcpEndpointFactory::class, static function (Application $app): ZitadelMcpEndpointFactory {
                $origins = $app->make(Repository::class)->get('zitadel.mcp.origins', []);

                return new ZitadelMcpEndpointFactory(
                    $app->make(ZitadelAuth::class),
                    is_array($origins) ? array_values(array_filter($origins, is_string(...))) : [],
                    $app->make(Repository::class)->get('zitadel.mcp.visible_to_everyone', false) === true,
                );
            });
        }
        // A controller can ask for the caller; it is null when there is none.
        $this->app->bind(ZitadelUserSession::class, static fn(Application $app): ?ZitadelUserSession => self::session($app));
        $this->app->bind(ZitadelPrincipal::class, static fn(Application $app): ?ZitadelPrincipal => self::caller($app));
    }

    /** The session of the request. As with `auth:zitadel`, none for a write from another origin. */
    private static function session(Application $app): ?ZitadelUserSession
    {
        $request = $app->make(Request::class);
        $session = $request->attributes->get(ZitadelUserSession::class);
        if (!$session instanceof ZitadelUserSession) {
            return null;
        }

        return CrossSite::writes($app->make(ZitadelRequestAdapter::class)->toPsr($request)) ? null : $session;
    }

    /** Who sent the request: the principal of a guard, or else the user of the session. */
    private static function caller(Application $app): ?ZitadelPrincipal
    {
        $attributes = $app->make(Request::class)->attributes;
        $session = self::session($app);
        // A session does not speak for that write, whoever put the principal there.
        if ($session === null && $attributes->get(ZitadelUserSession::class) instanceof ZitadelUserSession) {
            return null;
        }
        $principal = $attributes->get(ZitadelPrincipal::class);
        if ($principal instanceof ZitadelPrincipal) {
            return $principal;
        }

        try {
            $session?->accessToken();
        } catch (ZitadelTemporaryException) {
            return null;
        }

        return $session?->principal($app->make(ZitadelAuth::class)->options->dialect);
    }

    /** `zitadel.resource.<name>` in the container, for each entry of `zitadel.resources`. */
    private function registerResources(): void
    {
        $config = $this->app->make(Repository::class);
        foreach (array_keys((array) $config->get('zitadel.resources', [])) as $name) {
            $this->app->singletonIf(
                'zitadel.resource.' . $name,
                static fn(Application $app): ZitadelProtectedResource => self::resource($app, (string) $name),
            );
        }
    }

    /** `Gate::allows('zitadel.role:admin', $team)`, and the other permissions of ZITADEL. */
    private function registerPermissions(): void
    {
        $this->callAfterResolving(GateContract::class, function (GateContract $gate): void {
            $gate->before(function (?Authenticatable $user, string $ability, array $arguments = []): ?bool {
                if (!str_starts_with($ability, 'zitadel.')) {
                    return null;
                }
                $principal = match (true) {
                    $user instanceof ZitadelUser => $user->principal,
                    // The caller of the request answers for nobody else.
                    $user === null || $user === $this->app->make(AuthFactory::class)->guard('zitadel')->user() => self::caller($this->app),
                    default => null,
                };

                return $principal !== null && $this->holds($principal, substr($ability, 8), $arguments[0] ?? null);
            });
        });
    }

    private function holds(ZitadelPrincipal $principal, string $permission, mixed $subject): bool
    {
        [$kind, $name] = explode(':', $permission, 2) + [1 => ''];
        $auth = $this->app->make(ZitadelAuth::class);
        if ($kind === 'action') {
            if ($subject !== null && !$subject instanceof ZitadelObjectRef) {
                return false;
            }
            try {
                return $auth->can($principal, new ZitadelAction($name), object: $subject);
            } catch (ZitadelConfigInvalidException $e) {
                throw $e;
            } catch (ZitadelAuthException $e) {
                throw new HttpException(503, $e->errorCode->value, $e, ['Retry-After' => '5']);
            }
        }
        if ($kind === 'role') {
            // A subject that names no team must not widen the question to every team.
            if ($subject !== null && !is_string($subject) && !$subject instanceof ZitadelTeamId) {
                return false;
            }
            $guard = $auth->guards->role(new ZitadelRole($name), is_string($subject) ? new ZitadelTeamId($subject) : $subject);
        } else {
            $guard = match ($kind) {
                'scope' => $auth->guards->scope(new ZitadelScope($name)),
                'mfa' => $auth->guards->stepUp(new ZitadelAssurance(mfa: true)),
                'no_actor' => $auth->guards->noActor(),
                'step_up' => $auth->guards->stepUp($subject instanceof ZitadelAssurance ? $subject : $this->assurance($name)),
                default => throw new ZitadelConfigInvalidException('zitadel.' . $permission, 'is not a permission of Zitadel'),
            };
        }

        return $guard->decide(new ServerRequest('GET', '/')->withAttribute(ZitadelPrincipal::class, $principal))
            instanceof ZitadelProceed;
    }

    private function assurance(string $name): ZitadelAssurance
    {
        $key = 'zitadel.assurances.' . $name;
        $settings = $this->app->make(Repository::class)->get($key);
        if (!is_array($settings) || array_diff_key($settings, ['mfa' => true, 'max_age' => true, 'acr' => true]) !== []) {
            throw new ZitadelConfigInvalidException($key, 'must hold only mfa, max_age and acr');
        }
        $mfa = $settings['mfa'] ?? false;
        $maxAge = $settings['max_age'] ?? null;
        $acr = $settings['acr'] ?? [];
        if (!is_bool($mfa) || ($maxAge !== null && (!is_int($maxAge) || $maxAge < 1))) {
            throw new ZitadelConfigInvalidException($key, 'needs a boolean mfa and a max_age in seconds');
        }
        $acr = self::texts($acr, $key . '.acr');
        if (!$mfa && $maxAge === null && $acr === []) {
            throw new ZitadelConfigInvalidException($key, 'asks for nothing');
        }

        return new ZitadelAssurance(
            mfa: $mfa,
            maxAge: $maxAge === null ? null : new \DateInterval('PT' . $maxAge . 'S'),
            acr: $acr,
        );
    }

    /**
     * A value that is left out of a rule would make it weaker, so nothing is dropped.
     *
     * @return list<string>
     */
    private static function texts(mixed $values, string $key): array
    {
        if (!is_array($values) || !array_all($values, static fn(mixed $v): bool => is_string($v) && $v !== '')) {
            throw new ZitadelConfigInvalidException($key, 'must be a list of texts');
        }

        return array_values(array_filter($values, is_string(...)));
    }

    /** The decision point of `zitadel.authzen`, built at the first question. */
    private function authZen(Application $app): ?ZitadelDeciderInterface
    {
        $config = $app->make(Repository::class);
        $endpoint = $config->get('zitadel.authzen.endpoint');
        if (!is_string($endpoint)) {
            return null;
        }
        $encoding = $config->get('zitadel.authzen.id_encoding', 'none');

        return new class ($app, $endpoint, ZitadelIdEncoding::from(is_string($encoding) ? $encoding : '')) implements ZitadelDeciderInterface {
            private ?ZitadelAuthZenDecider $decider = null;

            public function __construct(
                private readonly Application $app,
                private readonly string $endpoint,
                private readonly ZitadelIdEncoding $encoding,
            ) {}

            #[\Override]
            public function decide(array $questions): array
            {
                $this->decider ??= new ZitadelAuthZenDecider(
                    $this->app->make(ZitadelAuth::class),
                    $this->endpoint === '' ? null : $this->endpoint,
                    idEncoding: $this->encoding,
                );

                return $this->decider->decide($questions);
            }
        };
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
        $project = $this->app->make(Repository::class)->get('zitadel.project_id');
        if (is_string($project) && $project !== '') {
            EncryptCookies::except(self::hostedCookieNames(new ZitadelProjectId($project)));
        }
        $this->callAfterResolving(Kernel::class, static function (Kernel $kernel): void {
            if ($kernel instanceof HttpKernel) {
                $kernel->pushMiddleware(ZitadelSessionMiddleware::class);
            }
        });
        $this->registerGuard();
        $this->registerLoginRoute();
        $this->registerPermissions();
        $this->registerResources();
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
                $auth = app(ZitadelAuth::class);
                if ($auth->hosted) {
                    return self::loginPage($auth, $request);
                }
                $return = $request->isMethod('GET') ? '?return_to=' . rawurlencode($request->getRequestUri()) : '';

                return self::routePath($auth->config->redirectUrl?->toRawString(), 'login') . $return;
            });
        });
    }

    /** The login page of the application for a guest of the hosted mode. */
    private static function loginPage(ZitadelAuth $auth, Request $request): string
    {
        $mark = $request->attributes->get(ZitadelSessions::CHECKED);
        $checked = is_array($mark) && ($mark[0] ?? null) === $auth->sessions ? ($mark[1] ?? null) : null;
        if ($checked instanceof ZitadelTemporaryException) {
            throw new HttpException(503, $checked->errorCode->value, $checked, ['Retry-After' => '5']);
        }
        // A guard on the login page itself would send the browser there without end.
        if ('/' . ltrim($request->path(), '/') === $auth->config->loginPath) {
            throw new HttpException(500, ZitadelErrorCode::ConfigInvalid->value);
        }
        $uri = $request->isMethod('GET') ? $request->getRequestUri() : '/';

        return ZitadelLogin::loginPageUrl($auth->config->loginPath, $uri, $auth->config->signIn)->toRawString();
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

    /**
     * The cookies of the hosted mode: those of the application and of the server, over HTTPS and,
     * on a loopback address, over HTTP.
     *
     * @return list<string>
     */
    private static function hostedCookieNames(ZitadelProjectId $project): array
    {
        $own = str_replace(['.', '~'], ['%2E', '%7E'], rawurlencode($project->value));
        $names = ['zitadel_session', 'zitadel_session_' . $own];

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
            ZitadelHttpClient::from($client, new HttpFactory()),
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

        $loginPath = $values['login_path'] ?? ZitadelAuthConfig::DEFAULT_LOGIN_PATH;
        $signIn = $values['sign_in'] ?? [];
        $trust = $values['trust_forwarded_headers'] ?? false;
        $timeout = $values['proxy_timeout'] ?? null;
        if (!is_string($loginPath)) {
            throw new ZitadelConfigInvalidException('login_path', 'must be a text');
        }
        if (!is_array($signIn) || array_diff_key($signIn, ['account_name' => true, 'flow_purpose' => true, 'team_id' => true]) !== []) {
            throw new ZitadelConfigInvalidException('sign_in', 'must hold only account_name, flow_purpose and team_id');
        }
        if (!is_bool($trust)) {
            throw new ZitadelConfigInvalidException('trust_forwarded_headers', 'must be true or false');
        }
        $limit = $timeout === null ? null : (is_scalar($timeout) ? (string) $timeout : '');
        if ($limit !== null && preg_match('/^[1-9][0-9]{0,8}$/D', $limit) !== 1) {
            throw new ZitadelConfigInvalidException('proxy_timeout', 'must be a number of whole seconds');
        }
        $text = static function (string $key) use ($signIn): ?string {
            $value = $signIn[$key] ?? null;

            return $value === null || is_string($value) ? $value : throw new ZitadelConfigInvalidException('sign_in.' . $key, 'must be a text');
        };

        return ZitadelAuthConfig::fromEnv(
            $this->environment($settings),
            array_map(static fn(string $s): ZitadelScope => new ZitadelScope($s), preg_split('/\s+/', $scopes, -1, PREG_SPLIT_NO_EMPTY) ?: []),
            $returnTo,
            $seconds === null ? null : new \DateInterval('PT' . $seconds . 'S'),
            $loginPath,
            new ZitadelSignInOptions($text('account_name'), $text('flow_purpose'), $text('team_id')),
            $trust,
            $limit === null ? null : new \DateInterval('PT' . $limit . 'S'),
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
            'url' => 'ZITADEL_URL',
            'project_id' => 'ZITADEL_PROJECT_ID',
            'project_secret' => 'ZITADEL_PROJECT_SECRET',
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
            EncryptCookies::except(self::hostedCookieNames($source->projectId));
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
                ?? ($app->bound(ZitadelDeciderInterface::class) ? $app->make(ZitadelDeciderInterface::class) : $this->authZen($app)),
            algorithms: $base->algorithms,
            authorizeSteps: [...$base->authorizeSteps, ...self::tagged($app, 'zitadel.authorize_step', ZitadelAuthorizeStepInterface::class)],
            loginHooks: [
                ...$base->loginHooks,
                ...self::tagged($app, 'zitadel.login_hook', ZitadelLoginHookInterface::class),
                $this->loginHook($app, $base),
            ],
            mfaAcrValues: $base->mfaAcrValues,
            allowedPrivateHosts: $base->allowedPrivateHosts,
            tokenVerifier: $base->tokenVerifier,
            serverMetadata: $base->serverMetadata,
            proofSender: $base->proofSender,
            logoutReceivers: $base->logoutReceivers,
            defaultGuard: $base->defaultGuard,
            signingKeys: $base->signingKeys,
            dpop: $base->dpop,
        );
    }

    /**
     * @template T of object
     * @param class-string<T> $type
     * @return list<T>
     */
    private static function tagged(Application $app, string $tag, string $type): array
    {
        $found = [];
        foreach ($app->tagged($tag) as $part) {
            $found[] = $part instanceof $type ? $part : throw new ZitadelConfigInvalidException($tag, 'holds a part that is no ' . $type);
        }

        return $found;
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
