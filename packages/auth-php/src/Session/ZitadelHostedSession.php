<?php

declare(strict_types=1);

namespace Zitadel\Auth\Session;

use Psr\Clock\ClockInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;
use Zitadel\Auth\Grant\ZitadelTokenSet;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Identifier\ZitadelProjectId;
use Zitadel\Auth\Identifier\ZitadelServerSessionId;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Internal\Address;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Internal\Transport;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Port\ZitadelMemoryCache;

/**
 * Reads the session of the Zitadel web components. The session lives at ZITADEL, and the cookie
 * holds its token. `ZitadelAuth` gives it the address of the server.
 */
final readonly class ZitadelHostedSession implements ZitadelUserSessionSourceInterface
{
    private const string SERVER_COOKIE = 'zitadel_session';
    private const string SENT_COOKIE = '__Host-zitadel_session';
    private const int FOREIGN_SECONDS = 300;

    /** The cookie of the application at its fixed address. */
    public string $cookieName;

    private ZitadelCacheInterface $cache;

    /**
     * @param bool $secure false for an application on plain HTTP on a loopback address
     * @param ZitadelCacheInterface|null $cache remembers the sessions of other projects
     * @param bool $perRequestOrigin reads the address of the application from each request
     * @param bool $trustForwardedHeaders reads the address from X-Forwarded-Host and -Proto
     */
    public function __construct(
        public ZitadelProjectId $projectId,
        #[\SensitiveParameter]
        public ZitadelSecret $projectSecret,
        private ZitadelHttpClient $http,
        private ClockInterface $clock,
        private ?ZitadelIssuer $server = null,
        private bool $secure = true,
        ?ZitadelCacheInterface $cache = null,
        private bool $perRequestOrigin = false,
        public bool $trustForwardedHeaders = false,
    ) {
        $this->cache = $cache ?? new ZitadelMemoryCache(clock: $clock);
        $this->cookieName = $this->names($secure)[0];
    }

    /** @internal */
    #[\NoDiscard]
    public function forServer(ZitadelIssuer $server, bool $secure = true): self
    {
        return new self($this->projectId, $this->projectSecret, $this->http, $this->clock, $server, $secure, $this->cache, $this->perRequestOrigin, $this->trustForwardedHeaders);
    }

    /**
     * A copy for one application: its cache and how it learns its address.
     *
     * @internal
     */
    #[\NoDiscard]
    public function with(ZitadelCacheInterface $cache, bool $perRequestOrigin, bool $trustForwardedHeaders): self
    {
        return new self($this->projectId, $this->projectSecret, $this->http, $this->clock, $this->server, $this->secure, $cache, $perRequestOrigin, $trustForwardedHeaders);
    }

    /**
     * The names of the session cookie of the application and of the cookie of the server.
     *
     * @return array{string, string}
     *
     * @internal
     */
    public function cookieNames(ServerRequestInterface $request): array
    {
        return $this->names($this->secure($request));
    }

    /**
     * The scheme and host under which the browser reached the application.
     *
     * @return array{string, string}
     *
     * @internal
     */
    public function origin(ServerRequestInterface $request): array
    {
        $scheme = $request->getUri()->getScheme();
        $scheme = $scheme === '' ? 'http' : $scheme;
        $host = $request->getHeaderLine('Host');
        $host = $host === '' ? $request->getUri()->getAuthority() : $host;
        if ($this->trustForwardedHeaders) {
            $first = static fn(string $name): string => trim(explode(',', $request->getHeaderLine($name))[0]);
            [$proto, $forwarded] = [strtolower($first('X-Forwarded-Proto')), $first('X-Forwarded-Host')];
            $scheme = $proto === '' ? $scheme : $proto;
            $host = $forwarded === '' ? $host : $forwarded;
        }

        return [$scheme, $host];
    }

    /**
     * A session cookie for one request. A max age of zero deletes it.
     *
     * @internal
     */
    public function cookie(ServerRequestInterface $request, string $name, #[\SensitiveParameter] string $value, ?int $maxAge): ZitadelCookie
    {
        return new ZitadelCookie($name, $value, $maxAge, $this->secure($request));
    }

    /**
     * Asks ZITADEL about the session of the request.
     *
     * @return array{?ZitadelUserSession, list<ZitadelCookie>} the session, and a cookie to set when
     *                                                        it was copied from the cookie of the
     *                                                        server or refused
     * @throws ZitadelServerUnavailableException when nothing could be decided
     *
     * @internal
     */
    public function probe(ServerRequestInterface $request): array
    {
        [$own, $shared] = $this->cookieNames($request);
        $name = $own;
        $token = ZitadelCookie::read($request, $own);
        if ($token === null) {
            $name = $shared;
            $token = ZitadelCookie::read($request, $shared);
        }
        if ($token === null || !self::cookieValue($token) || $this->foreign($token)) {
            return [null, []];
        }
        try {
            [$status, $body] = $this->call('GET', 'sessions/me', $token);
        } catch (ZitadelServerRefusedException $e) {
            throw new ZitadelServerUnavailableException('The session cannot be read.', $e);
        }
        [$verdict, $session] = $this->judge($token, $status, $body);
        if ($verdict === 'undecided') {
            throw new ZitadelServerUnavailableException('The session cannot be read.');
        }
        if ($verdict === 'refused') {
            return [null, [$this->cookie($request, $name, '', 0)]];
        }
        if ($session === null) {
            return [null, []];
        }

        return [$session, $name === $shared ? [$this->cookie($request, $own, $token, $this->lifetime($session))] : []];
    }

    #[\Override]
    public function load(ServerRequestInterface $request): ?ZitadelUserSession
    {
        return $this->probe($request)[0];
    }

    /**
     * The cookie of the application for a session that the cookie of the server holds, from the
     * answer of `GET sessions/me`. Null when the answer signs in no user of this project.
     *
     * @internal
     */
    public function copy(ServerRequestInterface $request, #[\SensitiveParameter] string $token, int $status, string $body): ?ZitadelCookie
    {
        $session = $this->judge($token, $status, $body)[1];

        return $session === null ? null : $this->cookie($request, $this->cookieNames($request)[0], $token, $this->lifetime($session));
    }

    /**
     * True when the cookie of the server must be cleared as the application signs a user in or out:
     * it holds a session of this project, which a sign-out also ends, or a dead one. A session of
     * another project, a JWT, and one that the server says nothing about stay.
     *
     * @internal
     */
    public function retire(#[\SensitiveParameter] string $token, bool $signOut): bool
    {
        if (!self::cookieValue($token) || self::isJwt($token)) {
            return false;
        }
        try {
            [$status, $body] = $this->call('GET', 'sessions/me', $token);
        } catch (ZitadelServerRefusedException|ZitadelServerUnavailableException) {
            return false;
        }
        if ($status === 401) {
            return true;
        }
        $answer = Json::object($body);
        if ($status === 403 || $status === 404) {
            return ($answer['code'] ?? null) === 'sess.not_found';
        }
        if ($status !== 200 || ($answer['project_id'] ?? null) !== $this->projectId->value) {
            return false;
        }
        if ($signOut) {
            // The browser drops the cookie also when the server does not answer.
            $this->tryRevoke($token);
        }

        return true;
    }

    /**
     * Ends the session of the request. The cookies to clear are returned also when ZITADEL does not
     * answer, with the one of the server when it holds a session of this project.
     *
     * @return list<ZitadelCookie>
     *
     * @internal
     */
    public function signOut(ServerRequestInterface $request): array
    {
        [$own, $shared] = $this->cookieNames($request);
        $cookies = [];
        $token = ZitadelCookie::read($request, $own);
        if ($token !== null) {
            if (self::cookieValue($token)) {
                $this->tryRevoke($token);
            }
            $cookies[] = $this->cookie($request, $own, '', 0);
        }
        $token = ZitadelCookie::read($request, $shared);
        if ($token !== null && $this->retire($token, true)) {
            $cookies[] = $this->cookie($request, $shared, '', 0);
        }

        return $cookies;
    }

    /**
     * The reads of the own data of the user of a session, or null without a session.
     *
     * @internal
     */
    public function me(?ZitadelUserSession $session): ?ZitadelMe
    {
        return $session === null ? null : new ZitadelMe(
            $this->http,
            $this->server(),
            $this->projectId,
            $session->tokens->accessToken,
        );
    }

    /** Changes nothing, because ZITADEL holds the session. */
    #[\Override]
    public function save(ZitadelUserSession $session): array
    {
        return [];
    }

    /** Ends the session at ZITADEL and clears the cookie. */
    #[\Override]
    public function end(ZitadelUserSession $session): array
    {
        $this->revoke($session->tokens->accessToken->reveal());

        return [new ZitadelCookie($this->cookieName, '', 0, $this->secure)];
    }

    /** Ends a session at ZITADEL, which needs its CSRF token. */
    private function revoke(#[\SensitiveParameter] string $token): void
    {
        [$status, $body] = $this->call('GET', 'sessions/me/csrf', $token);
        if ($status === 401) {
            return;
        }
        $csrf = $status === 200 ? Json::object($body)['csrf_token'] ?? null : null;
        if (!is_string($csrf)) {
            throw new ZitadelServerRefusedException('The session cannot be ended.');
        }
        [$status] = $this->call('DELETE', 'sessions/me', $token, $csrf);
        if ($status >= 300 && $status !== 401 && $status !== 404) {
            throw new ZitadelServerRefusedException('The session cannot be ended.');
        }
    }

    private function tryRevoke(#[\SensitiveParameter] string $token): void
    {
        try {
            $this->revoke($token);
        } catch (ZitadelServerRefusedException|ZitadelServerUnavailableException) {
            // The cookie is cleared all the same.
        }
    }

    /** @return array{'live'|'anonymous'|'refused'|'undecided', ?ZitadelUserSession} */
    private function judge(#[\SensitiveParameter] string $token, int $status, string $body): array
    {
        $answer = Json::object($body);
        $code = $answer['code'] ?? null;
        if ($status === 401 || ($status === 404 && $code === 'sess.not_found')) {
            return ['refused', null];
        }
        if ($status === 403 && $code === 'sess.project_mismatch') {
            $this->remember($token);

            return ['anonymous', null];
        }
        if ($status !== 200 || $answer === null) {
            return ['undecided', null];
        }
        if (($answer['project_id'] ?? null) !== $this->projectId->value) {
            $this->remember($token);

            return ['anonymous', null];
        }
        $id = $answer['session_id'] ?? null;
        $user = $answer['user_id'] ?? null;
        $expires = is_string($answer['expires_at'] ?? null) ? strtotime($answer['expires_at']) : false;
        $now = $this->clock->now()->getTimestamp();
        if (!is_string($id) || $id === '' || !is_string($user) || $user === '' || ($expires !== false && $expires <= $now)) {
            return ['anonymous', null];
        }
        $named = is_array($answer['user'] ?? null) ? $answer['user'] : [];
        $text = static fn(string $field): ?string => is_string($named[$field] ?? null) && $named[$field] !== '' ? $named[$field] : null;

        return ['live', new ZitadelUserSession(
            new ZitadelSessionId($id),
            new ZitadelUserId($user),
            new ZitadelTokenSet(new ZitadelAccessToken($token), $expires === false ? null : $expires),
            $now,
            $now,
            $this->clock,
            serverSessionId: new ZitadelServerSessionId($id),
            stored: true,
            identifier: $text('identifier'),
            identifierProperty: $text('identifier_property'),
            display: $text('display'),
        )];
    }

    /** @return array{int, string} */
    private function call(string $method, string $path, #[\SensitiveParameter] string $token, ?string $csrf = null): array
    {
        $server = $this->server();
        $request = $this->http->requestFactory->createRequest(
            $method,
            rtrim($server->value, '/') . '/api/v1/projects/' . rawurlencode($this->projectId->value) . '/' . $path,
        )
            ->withHeader('Accept', 'application/json')
            ->withHeader('Cookie', self::SENT_COOKIE . '=' . $token);
        if ($csrf !== null) {
            $request = $request->withHeader('X-Zitadel-CSRF', $csrf);
        }
        $host = $this->http->uriFactory->createUri($server->value)->getHost();
        [$status, $body] = new Transport($this->http, [$host])->send($request);

        return [$status, $body];
    }

    private function server(): ZitadelIssuer
    {
        return $this->server ?? throw new ZitadelConfigInvalidException('sessionSource', 'has no server address');
    }

    private function secure(ServerRequestInterface $request): bool
    {
        if (!$this->perRequestOrigin) {
            return $this->secure;
        }
        [$scheme, $host] = $this->origin($request);

        return $scheme !== 'http' || !Address::isLoopback((string) preg_replace('/:\d*$/', '', $host));
    }

    /**
     * The project ID is escaped, so that any one gives a cookie name.
     *
     * @return array{string, string}
     */
    private function names(bool $secure): array
    {
        $shared = $secure ? self::SENT_COOKIE : self::SERVER_COOKIE;

        return [$shared . '_' . str_replace(['.', '~'], ['%2E', '%7E'], rawurlencode($this->projectId->value)), $shared];
    }

    private function lifetime(ZitadelUserSession $session): ?int
    {
        $expires = $session->tokens->expiresAt;

        return $expires === null ? null : max(1, $expires - $this->clock->now()->getTimestamp());
    }

    private function foreign(#[\SensitiveParameter] string $token): bool
    {
        try {
            return $this->cache->get($this->foreignKey($token)) !== null;
        } catch (ZitadelStoreUnavailableException) {
            return false;
        }
    }

    private function remember(#[\SensitiveParameter] string $token): void
    {
        try {
            $this->cache->put($this->foreignKey($token), '1', self::FOREIGN_SECONDS);
        } catch (ZitadelStoreUnavailableException) {
            // The server is asked again.
        }
    }

    private function foreignKey(#[\SensitiveParameter] string $token): string
    {
        return 'zitadel:foreign:' . hash('sha256', $this->projectId->value . "\n" . $token);
    }

    /** The value goes into a header of a call, so only cookie characters pass. */
    private static function cookieValue(#[\SensitiveParameter] string $token): bool
    {
        return preg_match('/^[A-Za-z0-9._~+\/=-]+$/D', $token) === 1;
    }

    /** A header with an algorithm, then two more parts. */
    private static function isJwt(#[\SensitiveParameter] string $token): bool
    {
        $parts = explode('.', $token);
        $header = count($parts) < 3 ? null : Json::object((string) base64_decode(strtr($parts[0], '-_', '+/'), true));

        return is_string($header['alg'] ?? null) && $header['alg'] !== '';
    }
}
