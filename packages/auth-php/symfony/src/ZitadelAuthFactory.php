<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony;

use Nyholm\Psr7\Factory\Psr17Factory;
use Psr\Http\Client\ClientInterface;
use Psr\Log\LoggerInterface;
use Psr\Log\NullLogger;
use Symfony\Component\HttpClient\HttpClient;
use Symfony\Contracts\HttpClient\HttpClientInterface;
use Zitadel\Auth\Authorize\ZitadelAuthorizeStepInterface;
use Zitadel\Auth\Authzen\ZitadelIdEncoding;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Config\ZitadelSignInOptions;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Jose\ZitadelDecrypterInterface;
use Zitadel\Auth\Login\ZitadelLoginHookInterface;
use Zitadel\Auth\Permission\ZitadelDeciderInterface;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelFileLocker;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Port\ZitadelLockerInterface;
use Zitadel\Auth\Proof\ZitadelProofCheckerInterface;
use Zitadel\Auth\Resource\ZitadelProtectedResource;
use Zitadel\Auth\Session\ZitadelStoredSession;
use Zitadel\Auth\Session\ZitadelUserSessionSourceInterface;
use Zitadel\Auth\Session\ZitadelUserSessionStoreInterface;
use Zitadel\Auth\Symfony\Port\ZitadelLazyDecider;
use Zitadel\Auth\Webhook\ZitadelWebhookVerifier;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

/**
 * The factories of the container. They run when a service is first used, when the values of
 * `%env()%` are known.
 *
 * @internal
 */
final class ZitadelAuthFactory
{
    /** The keys of the configuration that describe the application at the login server. */
    public const array SETTINGS = [
        'issuer', 'client_id', 'client_secret', 'redirect_url', 'secret', 'session_idle', 'session_max',
        'scopes', 'default_return_to', 'leeway', 'url', 'project_id', 'project_secret', 'login_path', 'sign_in',
        'trust_forwarded_headers', 'proxy_timeout',
    ];

    private const array VARIABLES = [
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

    /**
     * The client of the library. It follows no redirect, and the time limit of the hosted mode is
     * `proxy_timeout`.
     *
     * @param array<array-key, mixed> $settings
     */
    public static function httpClient(#[\SensitiveParameter] array $settings): HttpClientInterface
    {
        return HttpClient::create(self::httpOptions($settings));
    }

    /**
     * @param array<array-key, mixed> $settings
     * @return array{max_redirects: int, timeout: int, max_duration: int}
     */
    public static function httpOptions(#[\SensitiveParameter] array $settings): array
    {
        $hosted = !in_array($settings['project_id'] ?? null, [null, ''], true) && in_array($settings['client_id'] ?? null, [null, ''], true);
        $limit = $settings['proxy_timeout'] ?? null;
        $seconds = !$hosted ? 10 : (is_numeric($limit) && (int) $limit > 0 ? (int) $limit : ZitadelAuthConfig::DEFAULT_PROXY_TIMEOUT);

        return ['max_redirects' => 0, 'timeout' => $seconds, 'max_duration' => $seconds];
    }

    /**
     * @param array<array-key, mixed> $settings
     * @param iterable<mixed> $loginHooks
     * @param iterable<mixed> $authorizeSteps
     */
    public static function create(
        #[\SensitiveParameter]
        array $settings,
        string $callbackPath,
        ClientInterface $client,
        Psr17Factory $factory,
        ZitadelCacheInterface $cache,
        ZitadelLockerInterface $locker,
        ?LoggerInterface $logger = null,
        ?ZitadelAuthOptions $options = null,
        ?ZitadelUserSessionSourceInterface $source = null,
        ?ZitadelUserSessionStoreInterface $store = null,
        ?ZitadelDeciderInterface $decider = null,
        iterable $loginHooks = [],
        iterable $authorizeSteps = [],
    ): ZitadelAuth {
        $config = self::config($settings);
        // The routes are fixed when the container is built, so the address must name the same path.
        if ($config->redirectUrl !== null && (rtrim($config->redirectUrl->getRawPath(), '/') ?: '/auth/callback') !== $callbackPath) {
            throw new ZitadelConfigInvalidException('ZITADEL_REDIRECT_URL', 'must have the path of `zitadel.callback_path`');
        }
        $base = $options ?? new ZitadelAuthOptions();
        $source ??= $base->sessionSource;
        if ($source === null && $store !== null && $config->redirectUrl !== null && $config->lifetime !== null) {
            $source = new ZitadelStoredSession(
                $store,
                new ZitadelSealer($config->secrets),
                $config->lifetime,
                $base->clock,
                $config->redirectUrl->getScheme() === 'https',
            );
        }
        $hooks = [...$base->loginHooks];
        foreach ($loginHooks as $hook) {
            if ($hook instanceof ZitadelLoginHookInterface) {
                $hooks[] = $hook;
            }
        }
        $steps = [...$base->authorizeSteps];
        foreach ($authorizeSteps as $step) {
            if ($step instanceof ZitadelAuthorizeStepInterface) {
                $steps[] = $step;
            }
        }

        // Every option is listed: one that is missing here would be lost silently.
        $merged = new ZitadelAuthOptions(
            sessionSource: $source,
            credential: $base->credential,
            locker: $base->locker instanceof ZitadelFileLocker ? $locker : $base->locker,
            clock: $base->clock,
            random: $base->random,
            logger: $base->logger instanceof NullLogger ? $logger ?? $base->logger : $base->logger,
            dialect: $base->dialect,
            decider: $base->decider ?? $decider,
            algorithms: $base->algorithms,
            authorizeSteps: $steps,
            loginHooks: $hooks,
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

        return new ZitadelAuth($config, ZitadelHttpClient::from($client, $factory), $cache, $merged);
    }

    /**
     * @param array<array-key, mixed> $settings one entry of `zitadel.resources`
     * @param array<mixed> $proofs
     */
    public static function resource(ZitadelAuth $auth, array $settings, array $proofs = []): ZitadelProtectedResource
    {
        $url = $settings['url'] ?? null;
        $type = $settings['token_type'] ?? null;
        $callers = array_map(ZitadelPrincipalKind::from(...), self::texts($settings, 'callers'));

        return $auth->resource(
            new ZitadelResourceUrl(is_string($url) ? $url : ''),
            audiences: array_map(static fn(string $a): ZitadelAudience => new ZitadelAudience($a), self::texts($settings, 'audiences')),
            roles: array_map(static fn(string $r): ZitadelRole => new ZitadelRole($r), self::texts($settings, 'roles')),
            scopes: array_map(static fn(string $s): ZitadelScope => new ZitadelScope($s), self::texts($settings, 'scopes')),
            callers: $callers === [] ? [ZitadelPrincipalKind::User] : $callers,
            verifier: ($settings['remote'] ?? false) === true ? $auth->verifiers->remote() : null,
            tokenType: is_string($type) ? $type : null,
            problemDetails: ($settings['problem_details'] ?? false) === true,
            proofs: array_values(array_map(
                static fn(mixed $proof): ZitadelProofCheckerInterface => $proof instanceof ZitadelProofCheckerInterface
                    ? $proof
                    : throw new ZitadelConfigInvalidException('proofs', 'is not a ZitadelProofCheckerInterface'),
                $proofs,
            )),
        );
    }

    /** The verifier of webhook calls from ZITADEL, which accepts each message once. */
    public static function webhook(
        ZitadelAuth $auth,
        ZitadelCacheInterface $replay,
        ?string $signingKey,
        int $tolerance,
        ?ZitadelDecrypterInterface $decrypter = null,
    ): ZitadelWebhookVerifier {
        if ($signingKey === null || $signingKey === '') {
            throw new ZitadelConfigInvalidException('webhook.signing_key', 'is set and empty');
        }

        return new ZitadelWebhookVerifier(new ZitadelSecret($signingKey), $auth->services->clock, $replay, $tolerance, $decrypter, $decrypter === null ? null : $auth->keys);
    }

    /** @param \Closure(): ZitadelAuth $auth */
    public static function authZen(\Closure $auth, ?string $endpoint, string $encoding): ZitadelDeciderInterface
    {
        return new ZitadelLazyDecider($auth, $endpoint === '' ? null : $endpoint, ZitadelIdEncoding::from($encoding));
    }

    /** @param array<array-key, mixed> $settings */
    private static function config(#[\SensitiveParameter] array $settings): ZitadelAuthConfig
    {
        // Under their environment names, so that a refusal names the variable. A value that is
        // set but empty stays, and the library refuses it.
        $env = [];
        foreach (self::VARIABLES as $key => $name) {
            $value = $settings[$key] ?? null;
            if ($value === null) {
                continue;
            }
            $env[$name] = is_scalar($value) ? (string) $value : throw new ZitadelConfigInvalidException($name, 'must be a text or a number');
        }
        $scopes = $settings['scopes'] ?? '';
        $returnTo = $settings['default_return_to'] ?? '/';
        $leeway = $settings['leeway'] ?? null;
        if (!is_string($scopes) || !is_string($returnTo)) {
            throw new ZitadelConfigInvalidException('scopes', 'and `default_return_to` must be texts');
        }
        $seconds = $leeway === null ? null : (is_scalar($leeway) ? (string) $leeway : '');
        if ($seconds !== null && preg_match('/^[0-9]{1,9}$/D', $seconds) !== 1) {
            throw new ZitadelConfigInvalidException('leeway', 'must be a number of whole seconds');
        }

        $loginPath = $settings['login_path'] ?? ZitadelAuthConfig::DEFAULT_LOGIN_PATH;
        $signIn = $settings['sign_in'] ?? [];
        $timeout = $settings['proxy_timeout'] ?? null;
        if (!is_string($loginPath) || !is_array($signIn)) {
            throw new ZitadelConfigInvalidException('login_path', 'must be a text, and `sign_in` a map');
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
            $env,
            array_map(static fn(string $s): ZitadelScope => new ZitadelScope($s), preg_split('/\s+/', $scopes, -1, PREG_SPLIT_NO_EMPTY) ?: []),
            $returnTo,
            $seconds === null ? null : new \DateInterval('PT' . $seconds . 'S'),
            $loginPath,
            new ZitadelSignInOptions($text('account_name'), $text('flow_purpose'), $text('team_id')),
            ($settings['trust_forwarded_headers'] ?? false) === true,
            $limit === null ? null : new \DateInterval('PT' . $limit . 'S'),
        );
    }

    /**
     * A value that is left out of a rule would make it weaker, so nothing is dropped.
     *
     * @param array<array-key, mixed> $settings
     * @return list<string>
     */
    private static function texts(array $settings, string $name): array
    {
        $value = $settings[$name] ?? [];
        if (!is_array($value) || !array_all($value, static fn(mixed $v): bool => is_string($v) && $v !== '')) {
            throw new ZitadelConfigInvalidException('resources.' . $name, 'must be a list of texts');
        }

        return array_values(array_filter($value, is_string(...)));
    }
}
