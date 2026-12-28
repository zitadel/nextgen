<?php

declare(strict_types=1);

namespace Zitadel\Auth;

use Psr\Clock\ClockInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Credential\ZitadelCredentialInterface;
use Zitadel\Auth\Credential\ZitadelPublicCredential;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Credential\ZitadelSecretCredential;
use Zitadel\Auth\Credential\ZitadelSignedCredential;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Dialect\ZitadelTokenVerifierInterface;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Grant\ZitadelServiceGrant;
use Zitadel\Auth\Grant\ZitadelTokenClient;
use Zitadel\Auth\Grant\ZitadelTokenRenewer;
use Zitadel\Auth\Guard\ZitadelGuardInterface;
use Zitadel\Auth\Guard\ZitadelGuards;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Internal\NoClientCredential;
use Zitadel\Auth\Internal\RefuseAll;
use Zitadel\Auth\Jose\ZitadelKeySet;
use Zitadel\Auth\Jose\ZitadelStandardAlgorithms;
use Zitadel\Auth\Login\ZitadelAttemptCookie;
use Zitadel\Auth\Login\ZitadelLogin;
use Zitadel\Auth\Logout\ZitadelBackChannelReceiver;
use Zitadel\Auth\Logout\ZitadelLogout;
use Zitadel\Auth\Metadata\ZitadelDiscovery;
use Zitadel\Auth\Metadata\ZitadelServerMetadata;
use Zitadel\Auth\Middleware\ZitadelRouteHandler;
use Zitadel\Auth\Middleware\ZitadelSessionMiddleware;
use Zitadel\Auth\Permission\ZitadelAction;
use Zitadel\Auth\Permission\ZitadelAnswer;
use Zitadel\Auth\Permission\ZitadelObjectRef;
use Zitadel\Auth\Permission\ZitadelQuestion;
use Zitadel\Auth\Permission\ZitadelRoleDecider;
use Zitadel\Auth\Permission\ZitadelScopeDecider;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelHttp;
use Zitadel\Auth\Port\ZitadelServices;
use Zitadel\Auth\Proof\ZitadelDPoPSender;
use Zitadel\Auth\Proof\ZitadelProofCheckerInterface;
use Zitadel\Auth\Proof\ZitadelProofSenderInterface;
use Zitadel\Auth\Proxy\ZitadelHostedProxy;
use Zitadel\Auth\Resource\ZitadelLocalVerifier;
use Zitadel\Auth\Resource\ZitadelProtectedResource;
use Zitadel\Auth\Resource\ZitadelVerifiers;
use Zitadel\Auth\Session\ZitadelCookieSession;
use Zitadel\Auth\Session\ZitadelHostedSession;
use Zitadel\Auth\Session\ZitadelMe;
use Zitadel\Auth\Session\ZitadelSessionIndexInterface;
use Zitadel\Auth\Session\ZitadelSessions;
use Zitadel\Auth\Session\ZitadelStoredSession;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Token\ZitadelServiceTokenSource;
use Zitadel\Auth\Token\ZitadelTokens;

/**
 * One object for the whole application. Every part also has a public constructor of its own.
 *
 * Web login needs a redirect address, secrets and a lifetime. Without them, `logout`, `sessions`
 * and `tokens` throw, and `login` cannot start a login.
 */
final class ZitadelAuth
{
    /** @internal the parts that the classes of the library share */
    public readonly ZitadelServices $services;
    public readonly ZitadelDiscovery $discovery;
    public readonly ZitadelTokenClient $tokenClient;
    public readonly ZitadelVerifiers $verifiers;
    private readonly ZitadelLogin $webLogin;
    private readonly ?ZitadelLogout $webLogout;
    private readonly ?ZitadelSessions $webSessions;
    private readonly ?ZitadelTokens $webTokens;
    private readonly ?ZitadelBackChannelReceiver $backChannel;

    /** How the application proves itself at the token endpoint. */
    public readonly ZitadelCredentialInterface $credential;

    /** The public keys of the login server. */
    public readonly ZitadelKeySet $keys;

    private readonly ?ZitadelHostedSession $hostedSource;

    /** The proof of each call with a token: the DPoP sender, else the `proofSender` option. */
    private readonly ?ZitadelProofSenderInterface $proofSender;

    /** @var array<string, ZitadelLocalVerifier> the verifiers of other issuers */
    private array $named = [];

    public function __construct(
        public readonly ZitadelAuthConfig $config,
        private readonly ZitadelHttp $http,
        private readonly ZitadelCacheInterface $cache,
        public readonly ZitadelAuthOptions $options = new ZitadelAuthOptions(),
    ) {
        $this->services = new ZitadelServices($http, $options->clock, $options->random, $cache, $options->locker, $options->logger);
        $hosts = [$http->uriFactory->createUri($config->issuer->value)->getHost(), ...$options->allowedPrivateHosts];
        $this->discovery = new ZitadelDiscovery($config->issuer, $http, $cache, $hosts, $options->serverMetadata, $this->services->clock);
        if ($options->credential !== null && $config->clientSecret !== null) {
            throw new ZitadelConfigInvalidException('clientSecret', 'cannot be set together with a credential');
        }
        // The hosted mode has no client. Its project stands in where the token endpoint wants a name.
        // A configuration without a client can verify tokens; a call that needs the client refuses.
        $client = $config->clientId ?? ($config->projectId === null ? null : new ZitadelClientId($config->projectId->value));
        if ($client === null) {
            $credential = $options->credential ?? new NoClientCredential();
        } else {
            $credential = $options->credential instanceof ZitadelSignedCredential
                ? $options->credential->bound($client, $config->issuer, $options->clock)
                : $options->credential ?? ($config->clientSecret === null
                ? new ZitadelPublicCredential($client)
                : new ZitadelSecretCredential($client, $config->clientSecret));
        }
        $this->credential = $credential;
        if ($options->dpop !== null && $options->proofSender !== null) {
            throw new ZitadelConfigInvalidException('proofSender', 'cannot be set together with dpop');
        }
        $dpop = $options->dpop === null ? null : new ZitadelDPoPSender($options->dpop, $options->clock);
        $this->proofSender = $dpop ?? $options->proofSender;
        $this->tokenClient = new ZitadelTokenClient($this->services, $this->discovery, $credential, $hosts, $dpop);
        $keys = new ZitadelKeySet($this->discovery, $http, $cache, $options->allowedPrivateHosts, $options->signingKeys);
        $this->keys = $keys;
        $algorithms = $options->algorithms === [] ? ZitadelStandardAlgorithms::all() : $options->algorithms;
        $this->verifiers = new ZitadelVerifiers($keys, $this->tokenClient, $options->dialect, $cache, $options->clock, $algorithms, $config->leewaySeconds());

        // A tool without web login still logs in through the loopback login, as a public client.
        $publicCredential = $client === null ? new NoClientCredential() : new ZitadelPublicCredential($client);
        $publicTokens = new ZitadelTokenClient($this->services, $this->discovery, $publicCredential, $hosts, $dpop);
        $redirectUrl = $config->redirectUrl;
        $source = $options->sessionSource;
        if ($source === null && $config->hosted()) {
            $source = new ZitadelHostedSession(
                $config->projectId ?? throw new ZitadelConfigInvalidException('projectId', 'is required'),
                $config->projectSecret ?? throw new ZitadelConfigInvalidException('projectSecret', 'is required'),
                $http,
                $options->clock,
            );
        }
        $hosted = $source instanceof ZitadelHostedSession;
        $this->hostedSource = $source instanceof ZitadelHostedSession
            ? $source->forServer($config->issuer, $redirectUrl?->getScheme() !== 'http')
                ->with($cache, $redirectUrl === null, $config->trustForwardedHeaders || $source->trustForwardedHeaders)
            : null;
        if ($hosted || $redirectUrl === null || $config->lifetime === null) {
            $this->webLogin = new ZitadelLogin(
                $config,
                $this->services,
                $this->tokenClient,
                $keys,
                $options->dialect,
                null,
                null,
                $algorithms,
                $options->authorizeSteps,
                $options->loginHooks,
                $options->mfaAcrValues,
                $publicTokens,
            );
            $this->webTokens = null;
            $this->backChannel = null;
            if ($this->hostedSource === null) {
                $this->webLogout = null;
                $this->webSessions = null;

                return;
            }
            $this->webSessions = new ZitadelSessions($this->hostedSource, null, $options->clock, $config->loginPath, $config->signIn);
            $this->webLogout = new ZitadelLogout(
                $this->services,
                $this->tokenClient,
                $this->hostedSource,
                null,
                $client ?? throw new ZitadelConfigInvalidException('clientId', 'is required for logout'),
                defaultReturnTo: $config->defaultReturnTo,
                app: $redirectUrl,
            );

            return;
        }
        // Only the address check of the configuration allows http, and only on loopback.
        $secure = $redirectUrl->getScheme() === 'https';
        $sealer = new ZitadelSealer($config->secrets);
        $source ??= new ZitadelCookieSession($sealer, $config->lifetime, $options->clock, $secure);
        $renewer = new ZitadelTokenRenewer($this->tokenClient, $sealer, $this->services);
        $this->webSessions = new ZitadelSessions($source, $renewer, $options->clock, $this->loginRoute());
        $this->webTokens = new ZitadelTokens($renewer, $this->tokenClient, $this->discovery, $this->services, $config->secrets, $this->proofSender, $options->dialect, $config->clientId);
        $this->webLogin = new ZitadelLogin(
            $config,
            $this->services,
            $this->tokenClient,
            $keys,
            $options->dialect,
            $source,
            new ZitadelAttemptCookie($sealer, $options->clock, $secure),
            $algorithms,
            $options->authorizeSteps,
            $options->loginHooks,
            $options->mfaAcrValues,
            $publicTokens,
        );
        $webClient = $client ?? throw new ZitadelConfigInvalidException('clientId', 'is required for web login');
        $index = $source instanceof ZitadelStoredSession ? $source->store : $source;
        $this->backChannel = $index instanceof ZitadelSessionIndexInterface
            ? new ZitadelBackChannelReceiver($this->services, $keys, $index, $config->issuer, $webClient, $algorithms, $config->leewaySeconds())
            : null;
        $this->webLogout = new ZitadelLogout(
            $this->services,
            $this->tokenClient,
            $source,
            $sealer,
            $webClient,
            $redirectUrl->withPath(ZitadelRouteHandler::base($this->callbackPath()) . 'logout/callback')->withQuery(null)->toRawString(),
            $config->defaultReturnTo,
            $secure,
            $this->backChannel,
        );
    }

    /** True when ZITADEL holds the sessions and the web components log the user in. */
    public bool $hosted {
        get => $this->hostedSource !== null;
    }

    public ZitadelLogin $login {
        get => $this->webLogin;
    }

    public ZitadelLogout $logout {
        get => $this->webLogout ?? throw self::noWebLogin();
    }

    public ZitadelSessions $sessions {
        get => $this->webSessions ?? throw self::noWebLogin();
    }

    public ZitadelTokens $tokens {
        get => $this->webTokens ?? throw self::noWebLogin();
    }

    public ZitadelGuards $guards {
        get => new ZitadelGuards(
            $this->webSessions,
            $this->options->dialect,
            $this->options->clock,
            $this->options->decider,
            $this->options->mfaAcrValues,
            $this->options->tokenVerifier ?? $this->verifiers->local(),
            $this->services->http,
            $this->config->leewaySeconds(),
            $this->webSessions === null || $this->hostedSource !== null ? null : $this->webLogin,
            $this->hostedSource === null ? $this->loginRoute() : $this->config->loginPath,
            $this->hostedSource === null ? null : $this->config->signIn,
        );
    }

    /** The cache that the application gave, for a replay guard or a webhook verifier. */
    public function cache(): ZitadelCacheInterface
    {
        return $this->services->cache;
    }

    /** The clock of the `clock` option. */
    public function clock(): ClockInterface
    {
        return $this->services->clock;
    }

    /** The addresses of the login server, from discovery. */
    public function metadata(): ZitadelServerMetadata
    {
        return $this->discovery->metadata();
    }

    /**
     * Reads what the first request needs, so that a wrong configuration shows at start.
     *
     * @throws Failure\ZitadelAuthException when the login server cannot be used
     */
    public function ready(): void
    {
        // The hosted mode needs no discovery.
        if ($this->hostedSource !== null) {
            return;
        }
        $metadata = $this->discovery->metadata();
        if ($this->options->signingKeys === []) {
            $metadata->endpoint('jwks_uri');
        }
    }

    /**
     * The reads of the own data of the signed-in user, for the hosted mode. Null without a session
     * of the request, which the session middleware or a guard loads.
     */
    public function me(ServerRequestInterface $request): ?ZitadelMe
    {
        $session = $request->getAttribute(ZitadelUserSession::class);

        return $this->hostedSource?->me($session instanceof ZitadelUserSession ? $session : null);
    }

    /**
     * May this caller do this? Roles and scopes need no network; an action needs the decider.
     * decide() gives the whole answer.
     */
    public function can(
        ZitadelPrincipal $principal,
        ZitadelRole|ZitadelScope|ZitadelAction $what,
        ?ZitadelTeamId $team = null,
        ?ZitadelObjectRef $object = null,
    ): bool {
        return $this->decide($principal, $what, $team, $object)->allowed;
    }

    /** The answer to the question of can(), with its reason. */
    public function decide(
        ZitadelPrincipal $principal,
        ZitadelRole|ZitadelScope|ZitadelAction $what,
        ?ZitadelTeamId $team = null,
        ?ZitadelObjectRef $object = null,
    ): ZitadelAnswer {
        return $this->ask([new ZitadelQuestion($principal, $what, $object, $team)])[0]
            ?? new ZitadelAnswer(false, 'no answer');
    }

    /**
     * May this caller do this with every one of the objects? True for no objects.
     * decideAll() gives the answers.
     *
     * @param list<ZitadelObjectRef> $objects
     */
    public function canAll(ZitadelPrincipal $principal, ZitadelRole|ZitadelScope|ZitadelAction $what, array $objects): bool
    {
        return array_all($this->decideAll($principal, $what, $objects), fn($answer) => $answer->allowed);
    }

    /**
     * @param list<ZitadelObjectRef> $objects
     * @return list<ZitadelAnswer> one for each object, in the same order
     */
    public function decideAll(ZitadelPrincipal $principal, ZitadelRole|ZitadelScope|ZitadelAction $what, array $objects): array
    {
        return $this->ask(array_map(
            static fn(ZitadelObjectRef $o): ZitadelQuestion => new ZitadelQuestion($principal, $what, $o),
            $objects,
        ));
    }

    /**
     * @param list<ZitadelQuestion> $questions all with the same subject
     * @return list<ZitadelAnswer>
     */
    private function ask(array $questions): array
    {
        $first = $questions[0] ?? null;
        if ($first === null) {
            return [];
        }
        $decider = match (true) {
            $first->object === null && $first->subject instanceof ZitadelRole => new ZitadelRoleDecider(),
            $first->object === null && $first->subject instanceof ZitadelScope => new ZitadelScopeDecider(),
            default => $this->options->decider,
        };
        if ($decider === null) {
            throw new ZitadelConfigInvalidException('decider', 'is required for this question');
        }
        $answers = $decider->decide($questions);

        // A missing or a surplus answer never allows anything.
        return count($answers) === count($questions)
            ? $answers
            : throw new ZitadelServerRefusedException('The decider did not answer every question.');
    }

    /** Serves `/auth/login`, the callback, logout and, with a session index, back-channel logout. */
    public function routes(): RequestHandlerInterface
    {
        $path = $this->callbackPath();

        $proxy = $this->hostedSource === null ? null : new ZitadelHostedProxy(
            $this->hostedSource,
            $this->config->issuer,
            $this->config->redirectUrl,
            $this->services->http,
            $this->config->loginPath,
            $this->options->clientAddress,
        );

        $receivers = [];
        $given = $this->options->logoutReceivers
            ?? ($this->backChannel === null ? [] : ['backchannel-logout' => $this->backChannel]);
        foreach ($given as $below => $receiver) {
            $full = ZitadelRouteHandler::base($this->hostedSource === null ? $path : '') . trim($below, '/');
            if (trim($below, '/') === '') {
                throw new ZitadelConfigInvalidException('logoutReceivers', 'has a receiver without a path');
            }
            if (isset($receivers[$full])) {
                throw new ZitadelConfigInvalidException('logoutReceivers', 'has two receivers on one path');
            }
            $receivers[$full] = $receiver;
        }

        return new ZitadelRouteHandler(
            $this->login,
            $this->logout,
            $this->services->http,
            $path,
            $receivers,
            $proxy,
            $this->config->redirectUrl,
            $this->webSessions,
        );
    }

    public function sessionMiddleware(): ZitadelSessionMiddleware
    {
        return new ZitadelSessionMiddleware($this->sessions, $this->services->http, $this->options->dialect);
    }

    /**
     * One API to protect. Without a verifier, JWT tokens are checked locally and opaque ones by
     * introspection. Give `verifiers->remote()` to ask ZITADEL for every token.
     *
     * @param list<ZitadelAudience> $audiences further accepted audiences
     * @param list<ZitadelProofCheckerInterface> $proofs further proofs that every request must pass
     * @param list<ZitadelRole> $roles
     * @param list<ZitadelScope> $scopes
     * @param non-empty-list<ZitadelPrincipalKind> $callers
     */
    public function resource(
        ZitadelResourceUrl $address,
        array $audiences = [],
        array $roles = [],
        array $scopes = [],
        array $callers = [ZitadelPrincipalKind::User],
        ?ZitadelTokenVerifierInterface $verifier = null,
        ?ZitadelIssuer $issuer = null,
        ?string $tokenType = null,
        bool $problemDetails = false,
        array $proofs = [],
    ): ZitadelProtectedResource {
        // Another issuer has its own keys, and never gets the credential of this application.
        $other = $issuer !== null && $issuer->value !== $this->config->issuer->value ? $issuer : null;

        return new ZitadelProtectedResource(
            $address,
            $issuer ?? $this->config->issuer,
            $verifier ?? ($other === null ? $this->verifiers->local() : $this->verifierOf($other)),
            $verifier === null && $other === null ? $this->verifiers->remote() : null,
            $scopes,
            $roles,
            $callers,
            $problemDetails,
            $audiences,
            $tokenType,
            $proofs,
        );
    }

    private function verifierOf(ZitadelIssuer $issuer): ZitadelLocalVerifier
    {
        return $this->named[$issuer->value] ??= $this->localVerifierOf($issuer);
    }

    private function localVerifierOf(ZitadelIssuer $issuer): ZitadelLocalVerifier
    {
        $hosts = [$this->http->uriFactory->createUri($issuer->value)->getHost(), ...$this->options->allowedPrivateHosts];
        $discovery = new ZitadelDiscovery($issuer, $this->http, $this->cache, $hosts);
        $algorithms = $this->options->algorithms === [] ? ZitadelStandardAlgorithms::all() : $this->options->algorithms;

        return new ZitadelLocalVerifier(
            new ZitadelKeySet($discovery, $this->http, $this->cache, $this->options->allowedPrivateHosts),
            $this->options->dialect,
            $this->options->clock,
            $algorithms,
            $this->config->leewaySeconds(),
        );
    }

    /**
     * A token source for a job without a user.
     *
     * @param list<ZitadelScope> $scopes
     */
    public function serviceTokens(array $scopes = [], ?ZitadelResourceUrl $resource = null): ZitadelServiceTokenSource
    {
        $client = $this->config->clientId ?? throw new ZitadelConfigInvalidException('clientId', 'is required for service tokens');

        return ZitadelServiceTokenSource::cached(
            $this->tokenClient,
            new ZitadelServiceGrant($scopes, $resource),
            $this->services,
            $this->config->secrets,
            implode("\n", [$this->config->issuer->value, $client->value]),
            $scopes,
            $resource,
            $this->proofSender,
        );
    }

    /** The guard of a route that names no guard: the `defaultGuard` option, else the login guard. */
    public function defaultGuard(): ZitadelGuardInterface
    {
        // Without web login no request has a session, so the default guard refuses each one.
        return $this->options->defaultGuard ?? ($this->webSessions === null
            ? new RefuseAll(401, ZitadelErrorCode::LoginRequired)
            : $this->guards->login());
    }

    /** The login route, which is next to the callback. */
    private function loginRoute(): string
    {
        return ZitadelRouteHandler::base($this->callbackPath()) . 'login';
    }

    /** The path of the callback, which every other route is next to. */
    private function callbackPath(): string
    {
        $path = rtrim($this->config->redirectUrl?->getRawPath() ?? '', '/');

        return $path === '' ? '/auth/callback' : $path;
    }

    private static function noWebLogin(): ZitadelConfigInvalidException
    {
        return new ZitadelConfigInvalidException('redirectUrl', 'is required for web login');
    }
}
