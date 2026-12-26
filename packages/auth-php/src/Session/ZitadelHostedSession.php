<?php

declare(strict_types=1);

namespace Zitadel\Auth\Session;

use Psr\Clock\ClockInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Grant\ZitadelTokenSet;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Identifier\ZitadelProjectId;
use Zitadel\Auth\Identifier\ZitadelServerSessionId;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Internal\Transport;
use Zitadel\Auth\Port\ZitadelHttp;

/**
 * Reads the session of the Zitadel web components. The session lives at ZITADEL, and the cookie
 * holds its token. `ZitadelAuth` gives it the address of the server.
 */
final readonly class ZitadelHostedSession implements ZitadelUserSessionSourceInterface
{
    private const string SERVER_COOKIE = '__Host-zitadel_session';

    public string $cookieName;

    public function __construct(
        public ZitadelProjectId $projectId,
        #[\SensitiveParameter]
        public ZitadelSecret $projectSecret,
        private ZitadelHttp $http,
        private ClockInterface $clock,
        private ?ZitadelIssuer $server = null,
        private bool $secure = true,
    ) {
        // A `__Host-` cookie needs https, so an application on a loopback address has no prefix.
        $this->cookieName = ($secure ? self::SERVER_COOKIE : substr(self::SERVER_COOKIE, 7)) . '_' . $projectId->value;
    }

    #[\NoDiscard]
    public function forServer(ZitadelIssuer $server, bool $secure = true): self
    {
        return new self($this->projectId, $this->projectSecret, $this->http, $this->clock, $server, $secure);
    }

    #[\Override]
    public function load(ServerRequestInterface $request): ?ZitadelUserSession
    {
        $token = ZitadelCookie::read($request, $this->cookieName);
        // The value goes into a header of the call, so only cookie characters pass.
        if ($token === null || preg_match('/^[A-Za-z0-9._~+\/=-]+$/D', $token) !== 1) {
            return null;
        }
        [$status, $body] = $this->call('GET', 'sessions/me', $token);
        if (in_array($status, [401, 403, 404], true)) {
            return null;
        }
        $answer = $status === 200 ? Json::object($body) : null;
        if ($answer === null) {
            throw new ZitadelServerRefusedException('The session cannot be read.');
        }
        $id = $answer['session_id'] ?? null;
        $user = $answer['user_id'] ?? null;
        $expires = is_string($answer['expires_at'] ?? null) ? strtotime($answer['expires_at']) : false;
        $now = $this->clock->now()->getTimestamp();
        // A session of another project does not count.
        if (
            ($answer['project_id'] ?? null) !== $this->projectId->value || !is_string($id) || $id === ''
            || !is_string($user) || $user === '' || ($expires !== false && $expires <= $now)
        ) {
            return null;
        }

        return new ZitadelUserSession(
            new ZitadelSessionId($id),
            new ZitadelUserId($user),
            new ZitadelTokenSet(new ZitadelAccessToken($token), $expires === false ? null : $expires),
            $now,
            $now,
            $this->clock,
            serverSessionId: new ZitadelServerSessionId($id),
            stored: true,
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
        $cleared = [new ZitadelCookie($this->cookieName, '', 0, $this->secure)];
        $token = $session->tokens->accessToken->reveal();
        [$status, $body] = $this->call('GET', 'sessions/me/csrf', $token);
        if ($status === 401) {
            return $cleared;
        }
        $csrf = $status === 200 ? Json::object($body)['csrf_token'] ?? null : null;
        if (!is_string($csrf)) {
            throw new ZitadelServerRefusedException('The session cannot be ended.');
        }
        [$status] = $this->call('DELETE', 'sessions/me', $token, $csrf);
        if ($status >= 300 && $status !== 401 && $status !== 404) {
            throw new ZitadelServerRefusedException('The session cannot be ended.');
        }

        return $cleared;
    }

    /** @return array{int, string} */
    private function call(string $method, string $path, #[\SensitiveParameter] string $token, ?string $csrf = null): array
    {
        $server = $this->server ?? throw new ZitadelConfigInvalidException('sessionSource', 'has no server address');
        $request = $this->http->requestFactory->createRequest($method, rtrim($server->value, '/') . '/api/v1/' . $path)
            ->withHeader('Accept', 'application/json')
            ->withHeader('Cookie', self::SERVER_COOKIE . '=' . $token);
        if ($csrf !== null) {
            $request = $request->withHeader('X-Zitadel-CSRF', $csrf);
        }
        $host = $this->http->uriFactory->createUri($server->value)->getHost();
        [$status, $body] = new Transport($this->http, [$host])->send($request);

        return [$status, $body];
    }
}
