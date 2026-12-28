<?php

declare(strict_types=1);

namespace Zitadel\Auth\Login;

use Psr\Http\Message\ServerRequestInterface;
use Random\Randomizer;
use Zitadel\Auth\Authorize\ZitadelAssuranceStep;
use Zitadel\Auth\Authorize\ZitadelAuthorizeAnswer;
use Zitadel\Auth\Authorize\ZitadelAuthorizeRequest;
use Zitadel\Auth\Authorize\ZitadelAuthorizeStepInterface;
use Zitadel\Auth\Authorize\ZitadelIssuerStep;
use Zitadel\Auth\Authorize\ZitadelPkceStep;
use Zitadel\Auth\Authorize\ZitadelResourceStep;
use Zitadel\Auth\Authorize\ZitadelStateStep;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Config\ZitadelSignInOptions;
use Zitadel\Auth\Dialect\ZitadelDialectInterface;
use Zitadel\Auth\Failure\ZitadelAssuranceRequiredException;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelCallbackInvalidException;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelLoginRefusedException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Grant\ZitadelCodeGrant;
use Zitadel\Auth\Grant\ZitadelTokenClient;
use Zitadel\Auth\Grant\ZitadelTokenSet;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelProjectId;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelServerSessionId;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Internal\Base64Url;
use Zitadel\Auth\Internal\Form;
use Zitadel\Auth\Internal\Telemetry;
use Zitadel\Auth\Jose\ZitadelAlgorithmInterface;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Jose\ZitadelJwt;
use Zitadel\Auth\Jose\ZitadelKeySet;
use Zitadel\Auth\Port\ZitadelServices;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Session\ZitadelUserSessionSourceInterface;
use Zitadel\Auth\Telemetry\ZitadelAttributes;

/**
 * Login with the authorization code and PKCE.
 */
final readonly class ZitadelLogin
{
    /** Not needed after the check, and they only grow the session. */
    private const array PROTOCOL_CLAIMS = ['nonce', 'at_hash', 'c_hash', 'iss', 'aud', 'exp', 'iat', 'nbf', 'jti', 'azp'];

    /** Parameters that no own step can change. */
    private const array GUARDED = ['response_type', 'client_id', 'redirect_uri', 'scope', 'state', 'nonce', 'code_challenge', 'code_challenge_method', 'request'];

    /**
     * @param list<ZitadelAuthorizeStepInterface> $steps own steps, after the built-in ones
     * @param list<ZitadelLoginHookInterface> $hooks
     * @param list<ZitadelAlgorithmInterface> $algorithms
     * @param list<string> $mfaAcrValues
     */
    public function __construct(
        private ZitadelAuthConfig $config,
        private ZitadelServices $services,
        private ZitadelTokenClient $tokens,
        private ZitadelKeySet $keys,
        private ZitadelDialectInterface $dialect,
        private ?ZitadelUserSessionSourceInterface $sessions,
        private ?ZitadelAttemptCookie $attempts,
        private array $algorithms,
        private array $steps = [],
        private array $hooks = [],
        private array $mfaAcrValues = ['mfa'],
        private ?ZitadelTokenClient $publicTokens = null,
    ) {}

    /**
     * Builds the address of the login page and the attempt cookie.
     *
     * @param ServerRequestInterface|null $request give it, so that the logins of other tabs stay valid
     */
    public function start(
        ZitadelLoginStartOptions $options = new ZitadelLoginStartOptions(),
        ?ServerRequestInterface $request = null,
    ): ZitadelRedirect {
        return Telemetry::span(
            ZitadelAttributes::SPAN_LOGIN_START,
            [ZitadelAttributes::AUTHORIZE_STEPS => count($this->steps)],
            fn(): ZitadelRedirect => $this->startTraced($options, $request),
        );
    }

    private function startTraced(
        ZitadelLoginStartOptions $options = new ZitadelLoginStartOptions(),
        ?ServerRequestInterface $request = null,
    ): ZitadelRedirect {
        [$attemptCookie] = $this->web();
        [$address, $attempt] = $this->authorize($options, $this->redirectUrl());
        $attempts = $request === null ? [] : $attemptCookie->read($request);

        return new ZitadelRedirect($address, [$attemptCookie->write([...$attempts, $attempt])]);
    }

    /**
     * The address of the login page for one attempt.
     *
     * @internal used by the loopback login
     * @return array{\Uri\Rfc3986\Uri, ZitadelLoginAttempt}
     */
    public function authorize(ZitadelLoginStartOptions $options, string $redirectUrl): array
    {
        $metadata = $this->tokens->metadata();
        $resources = array_map(static fn(ZitadelResourceUrl $r): string => $r->value, $options->resources);
        if (array_diff(array_keys($options->projects), $resources) !== []) {
            throw new ZitadelConfigInvalidException('projects', 'names an API that is not in resources');
        }
        $scopes = $this->scopes($options);
        $authorize = new ZitadelAuthorizeRequest([
            'response_type' => 'code',
            'client_id' => $this->client()->value,
            'redirect_uri' => $redirectUrl,
            'scope' => implode(' ', $scopes),
        ]);
        foreach ([
            'login_hint' => $options->loginHint,
            'ui_locales' => implode(' ', $options->uiLocales),
            'prompt' => $options->prompt?->value,
        ] as $name => $value) {
            if ($value !== null && $value !== '') {
                $authorize = $authorize->withParameter($name, $value);
            }
        }
        foreach ($this->builtIn($options) as $step) {
            $authorize = $step->prepare($authorize);
        }
        $secured = $authorize->parameters;
        foreach ($this->steps as $step) {
            $authorize = $step->prepare($authorize);
        }
        foreach (self::GUARDED as $name) {
            if (($secured[$name] ?? null) !== ($authorize->parameters[$name] ?? null)) {
                throw new ZitadelConfigInvalidException('authorizeSteps', 'must not change a protocol parameter');
            }
        }
        $address = $metadata->endpoint('authorization_endpoint');
        $query = $address->getRawQuery();
        $query = ($query === null ? '' : $query . '&') . Form::encode($authorize->parameters, PHP_QUERY_RFC3986);
        $attempt = new ZitadelLoginAttempt(
            (string) $authorize->state,
            (string) $authorize->nonce,
            (string) $authorize->verifier,
            $this->returnTo($options->returnTo),
            $this->services->clock->now()->getTimestamp(),
            $options->assurance,
            $scopes,
            $options->team?->value,
            $resources,
            array_map(static fn(ZitadelProjectId $p): string => $p->value, $options->projects),
        );

        return [$address->withQuery($query), $attempt];
    }

    /**
     * Reads the callback, checks it, exchanges the code, runs the hooks and saves the session.
     *
     * @throws ZitadelCallbackInvalidException when the answer does not belong to a login of this browser
     * @throws ZitadelLoginRefusedException when the login page or a hook refuses
     */
    public function finish(ServerRequestInterface $request): ZitadelLoginResult
    {
        return Telemetry::span(
            ZitadelAttributes::SPAN_LOGIN_CALLBACK,
            [],
            fn(): ZitadelLoginResult => $this->finishTraced($request),
        );
    }

    private function finishTraced(ServerRequestInterface $request): ZitadelLoginResult
    {
        [$attemptCookie, $sessions] = $this->web();
        $query = $request->getQueryParams();
        $state = $query['state'] ?? null;
        $attempts = $attemptCookie->read($request);
        $attempt = array_find($attempts, static fn(ZitadelLoginAttempt $a): bool => is_string($state) && hash_equals($a->state, $state));
        if ($attempt === null) {
            throw new ZitadelCallbackInvalidException('No login matches the answer.');
        }
        [$set, $claims] = $this->redeem($query, $attempt, $this->redirectUrl(), $this->tokens);
        $now = $this->services->clock->now()->getTimestamp();
        $session = $this->newSession($set, $claims, $now);
        // `accessTokenFor` gives tokens only for these APIs.
        foreach ($attempt->resources as $resource) {
            $project = $attempt->projects[$resource] ?? null;
            $session = $session->withResource(
                new ZitadelResourceUrl($resource),
                $project === null ? null : new ZitadelProjectId($project),
            );
        }
        foreach ($this->hooks as $hook) {
            try {
                $next = $hook->afterLogin($session);
            } catch (ZitadelLoginRefusedException $e) {
                throw $e;
            } catch (\Throwable $e) {
                throw new ZitadelLoginRefusedException('A login rule refused the login.', $e);
            }
            if (
                $next->userId->value !== $session->userId->value
                || $next->serverSessionId?->value !== $session->serverSessionId?->value
                || $next->tokens !== $session->tokens
            ) {
                throw new ZitadelConfigInvalidException('loginHooks', 'must not change the user, the server session or the tokens');
            }
            $session = $next;
        }
        $cookies = $sessions->save($session);
        $cookies[] = $attemptCookie->write(array_values(array_filter(
            $attempts,
            static fn(ZitadelLoginAttempt $a): bool => $a->state !== $attempt->state,
        )));

        return new ZitadelLoginResult($session, $cookies, new \Uri\Rfc3986\Uri($this->returnTo($attempt->returnTo)));
    }

    /**
     * Checks the answer of the login page and exchanges the code.
     *
     * @internal used by the loopback login
     * @param array<array-key, mixed> $query
     * @return array{ZitadelTokenSet, ZitadelClaims}
     */
    public function redeem(array $query, ZitadelLoginAttempt $attempt, string $redirectUrl, ?ZitadelTokenClient $tokens = null): array
    {
        $tokens ??= $this->publicTokens ?? $this->tokens;
        $metadata = $this->tokens->metadata();
        $answer = new ZitadelAuthorizeAnswer($query, $attempt->state, $metadata->issuer, $metadata->sendsIssuerInAnswer(), $attempt->verifier);
        foreach ([...$this->builtIn(new ZitadelLoginStartOptions()), ...$this->steps] as $step) {
            $answer = $step->accept($answer);
        }
        $error = $answer->parameter('error');
        if ($error !== null) {
            throw new ZitadelLoginRefusedException(
                'The login was refused.',
                serverError: $error,
                serverDescription: $answer->parameter('error_description'),
            );
        }
        $code = $answer->parameter('code') ?? throw new ZitadelCallbackInvalidException('The answer has no code.');
        // One use for each attempt, also when the cookie is replayed.
        $used = 'zitadel:attempt:' . Base64Url::encode(hash('sha256', $attempt->state, true));
        if (!$this->services->cache->addIfAbsent($used, ZitadelLoginAttempt::LIFE_SECONDS)) {
            throw new ZitadelCallbackInvalidException('The login was used before.');
        }
        try {
            $set = $tokens->send(new ZitadelCodeGrant(
                $code,
                $redirectUrl,
                $attempt->verifier,
                array_map(static fn(string $r): ZitadelResourceUrl => new ZitadelResourceUrl($r), $attempt->resources),
            ));
        } catch (ZitadelAuthException $e) {
            $this->release($used);
            throw $e;
        }
        // An answer without scope means that all asked scopes were granted (RFC 6749 section 5.1).
        if ($set->scopes === []) {
            $set = new ZitadelTokenSet(
                $set->accessToken,
                $set->expiresAt,
                $set->refreshToken,
                $set->idToken,
                array_map(static fn(string $s): ZitadelScope => new ZitadelScope($s), $attempt->scopes),
            );
        }
        $claims = $this->checkIdToken($set, $attempt->nonce);
        if ($attempt->team !== null && $this->dialect->principal($claims)->team?->value !== $attempt->team) {
            throw new ZitadelLoginRefusedException('The login is for another team.');
        }
        $now = $this->services->clock->now()->getTimestamp();
        if ($attempt->assurance !== null && !$attempt->assurance->isMet(
            $claims->string('acr'),
            $claims->strings('amr'),
            $claims->time('auth_time'),
            $now,
            $this->mfaAcrValues,
            $this->config->leewaySeconds(),
        )) {
            throw new ZitadelAssuranceRequiredException('The login is too weak or too old.', standard: 'RFC 9470');
        }

        return [$set, $claims];
    }

    /**
     * Anybody can start a login and send a code that is refused. Such an entry must not stay, or
     * they fill the cache of the replay checks. The cache has no delete, so it gets a short life.
     */
    private function release(string $key): void
    {
        try {
            $this->services->cache->put($key, '', 1);
        } catch (ZitadelAuthException $e) {
            $this->services->logger->warning('A login attempt was not released.', ['code' => $e->errorCode->value]);
        }
    }

    /** @return array{ZitadelAttemptCookie, ZitadelUserSessionSourceInterface} */
    private function web(): array
    {
        if ($this->attempts === null || $this->sessions === null) {
            throw new ZitadelConfigInvalidException('redirectUrl', 'is required for web login');
        }

        return [$this->attempts, $this->sessions];
    }

    /** @return list<ZitadelAuthorizeStepInterface> */
    private function builtIn(ZitadelLoginStartOptions $options): array
    {
        $steps = [new ZitadelStateStep($this->services->random), new ZitadelPkceStep($this->services->random), new ZitadelIssuerStep()];
        if ($options->assurance !== null) {
            $steps[] = new ZitadelAssuranceStep($options->assurance, $this->mfaAcrValues);
        }
        if ($options->resources !== []) {
            $steps[] = new ZitadelResourceStep(...$options->resources);
        }

        return $steps;
    }

    /** @return list<string> */
    private function scopes(ZitadelLoginStartOptions $options): array
    {
        $projects = [];
        foreach ($options->resources as $resource) {
            if (isset($options->projects[$resource->value])) {
                $projects[] = $options->projects[$resource->value];
            }
        }
        $scopes = [
            new ZitadelScope('openid'),
            ...($this->config->scopes === [] ? [new ZitadelScope('offline_access')] : $this->config->scopes),
            ...$options->scopes,
            ...$this->dialect->scopes($options->team, $options->idpHint, $projects),
        ];

        return array_values(array_unique(array_map(static fn(ZitadelScope $s): string => $s->value, $scopes)));
    }

    private function redirectUrl(): string
    {
        $url = $this->config->redirectUrl ?? throw new ZitadelConfigInvalidException('redirectUrl', 'is required for web login');

        return $url->toRawString();
    }

    private function returnTo(?string $value): string
    {
        return ($value === null ? null : ZitadelReturnTo::parse($value, $this->config->redirectUrl))
            ?? $this->config->defaultReturnTo;
    }

    private function checkIdToken(ZitadelTokenSet $set, string $nonce): ZitadelClaims
    {
        $token = $set->idToken ?? throw new ZitadelTokenInvalidException('The server sent no ID token.');
        $jwt = ZitadelJwt::parse($token->reveal());
        $jwt->accepted($this->algorithms);
        $jwt->verifyAny($this->keys->keys($jwt->keyId(), $jwt->algorithm()), $this->algorithms);
        $client = $this->client()->value;
        $jwt->validate($this->config->issuer, [new ZitadelAudience($client)], $this->services->clock->now()->getTimestamp(), leeway: $this->config->leewaySeconds());
        $claims = $jwt->claims;
        if (
            (array_key_exists('azp', $claims->all()) && $claims->get('azp') !== $client)
            || $claims->string('nonce') !== $nonce || $claims->string('sub') === null
        ) {
            throw new ZitadelTokenInvalidException('The ID token does not belong to this login.');
        }

        return $claims;
    }

    private function newSession(ZitadelTokenSet $set, ZitadelClaims $claims, int $now): ZitadelUserSession
    {
        $kept = new ZitadelClaims(array_diff_key($claims->all(), array_flip(self::PROTOCOL_CLAIMS)));
        $server = $claims->string('sid');
        $session = new ZitadelUserSession(
            id: new ZitadelSessionId(Base64Url::encode(new Randomizer($this->services->random)->getBytes(32))),
            userId: new ZitadelUserId((string) $claims->string('sub')),
            tokens: $set,
            createdAt: $now,
            lastUsed: $now,
            clock: $this->services->clock,
            serverSessionId: $server === null ? null : new ZitadelServerSessionId($server),
            authTime: $claims->time('auth_time'),
            acr: $claims->string('acr'),
            amr: $claims->strings('amr'),
            claims: $kept,
        );
        $principal = $session->principal($this->dialect);

        return new ZitadelUserSession(
            id: $session->id,
            userId: $session->userId,
            tokens: $set,
            createdAt: $now,
            lastUsed: $now,
            clock: $this->services->clock,
            serverSessionId: $session->serverSessionId,
            team: $principal->team,
            authTime: $session->authTime,
            acr: $session->acr,
            amr: $session->amr,
            actor: $principal->actor,
            claims: $kept,
        );
    }

    /**
     * The address of the login page of the hosted mode for a request: the requested path and query in `next`, and the
     * sign-in options. A `next` of the request or of the login path is left out, so that redirects
     * do not nest.
     *
     * @internal
     */
    public static function loginPageUrl(
        string $loginPath,
        \Uri\Rfc3986\Uri|string $request,
        ZitadelSignInOptions $options = new ZitadelSignInOptions(),
    ): \Uri\Rfc3986\Uri {
        [$path, $query] = $request instanceof \Uri\Rfc3986\Uri
            ? [$request->getRawPath(), $request->getRawQuery() ?? '']
            : [...explode('?', $request, 2), ''];
        // The slashes are collapsed, so that `next` is never read as another host.
        $next = '/' . ltrim($path, '/');
        $kept = self::without($query, ['next']);
        $next .= $kept === [] ? '' : '?' . implode('&', $kept);

        $set = array_filter(
            ['next' => $next, 'account_name' => $options->accountName, 'flow_purpose' => $options->flowPurpose, 'team_id' => $options->teamId],
            static fn(?string $value): bool => $value !== null && $value !== '',
        );
        $page = substr($loginPath, 0, strcspn($loginPath, '#'));
        $fragment = substr($loginPath, strlen($page));
        [$page, $own] = [...explode('?', $page, 2), ''];
        $pairs = [];
        foreach (self::without($own, array_keys($set)) as $pair) {
            [$name, $value] = [...explode('=', $pair, 2), ''];
            $pairs[] = [urldecode($name), urldecode($value)];
        }
        foreach ($set as $name => $value) {
            $pairs[] = [$name, $value];
        }
        usort($pairs, static fn(array $a, array $b): int => strcmp($a[0], $b[0]));
        $encode = static fn(string $text): string => str_replace('%2A', '*', urlencode($text));
        $encoded = array_map(static fn(array $pair): string => $encode($pair[0]) . '=' . $encode($pair[1]), $pairs);

        return new \Uri\Rfc3986\Uri($page . '?' . implode('&', $encoded) . $fragment);
    }

    /**
     * True when the query opens the login page with work to finish, so a signed-in user sees it too.
     *
     * @internal
     */
    public static function pendingSignIn(string $query): bool
    {
        foreach (explode('&', $query) as $pair) {
            [$name, $value] = [...explode('=', $pair, 2), ''];
            $name = urldecode($name);
            if (
                $name === 'auth_request' || $name === 'flow'
                || ($name === 'flow_purpose' && in_array(urldecode($value), ['profiling', 'reauth', 'link_account'], true))
            ) {
                return true;
            }
        }

        return false;
    }

    /**
     * @param list<string> $names
     * @return list<string> the pairs of the query that have another name
     */
    private static function without(string $query, array $names): array
    {
        return array_values(array_filter(
            explode('&', $query),
            static fn(string $pair): bool => $pair !== '' && !in_array(urldecode(explode('=', $pair, 2)[0]), $names, true),
        ));
    }

    private function client(): ZitadelClientId
    {
        return $this->config->clientId ?? throw new ZitadelConfigInvalidException('clientId', 'is required for web login');
    }
}
