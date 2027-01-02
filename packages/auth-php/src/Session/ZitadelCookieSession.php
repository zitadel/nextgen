<?php

declare(strict_types=1);

namespace Zitadel\Auth\Session;

use Psr\Clock\ClockInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Config\ZitadelLifetime;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Failure\ZitadelSessionTooLargeException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Internal\SessionCodec;

/**
 * Keeps the whole session in an encrypted cookie, split into at most 9 chunks when large.
 */
final readonly class ZitadelCookieSession implements ZitadelUserSessionSourceInterface
{
    private const string NAME = 'zitadel-session';
    private const int CHUNK = 4000;
    private const int CHUNKS = 9;
    private const string PURPOSE = 'session';

    private string $name;

    /** @param bool $secure false only for `http` on a loopback address; the name then has no `__Host-` prefix */
    public function __construct(
        private ZitadelSealer $sealer,
        private ZitadelLifetime $lifetime,
        private ClockInterface $clock,
        private bool $secure = true,
    ) {
        $this->name = ($secure ? '__Host-' : '') . self::NAME;
    }

    #[\Override]
    public function load(ServerRequestInterface $request): ?ZitadelUserSession
    {
        $found = $this->unsealed($request);
        if ($found === null) {
            return null;
        }

        return SessionCodec::decode($found[0], $this->lifetime, $this->clock)?->withStored($found[1]);
    }

    /**
     * The cookies that clear a session which the request holds, sealed by this library, but which
     * is past its idle or maximum life. Empty for any other request.
     *
     * @internal
     * @return list<ZitadelCookie>
     */
    public function lapsed(ServerRequestInterface $request): array
    {
        $found = $this->unsealed($request);
        if ($found === null || SessionCodec::decode($found[0], $this->lifetime, $this->clock) !== null) {
            return [];
        }

        return $this->cleared();
    }

    /**
     * The JSON of the sealed session that the cookies hold, and the number of chunks, or null.
     *
     * @return array{string, int}|null
     */
    private function unsealed(ServerRequestInterface $request): ?array
    {
        $value = ZitadelCookie::read($request, $this->name) ?? '';
        $chunks = 0;
        if ($value === '') {
            // PHP turns the dot of a cookie name into an underscore in $_COOKIE.
            while ($chunks < self::CHUNKS) {
                $part = ZitadelCookie::read($request, $this->name . '.' . ($chunks + 1))
                    ?? ZitadelCookie::read($request, $this->name . '_' . ($chunks + 1));
                if ($part === null) {
                    break;
                }
                $value .= $part;
                $chunks++;
            }
        }
        if ($value === '') {
            return null;
        }
        try {
            return [$this->sealer->open(self::PURPOSE, $value), $chunks];
        } catch (ZitadelTokenInvalidException) {
            return null;
        }
    }

    #[\Override]
    public function save(ZitadelUserSession $session): array
    {
        $value = $this->sealer->seal(self::PURPOSE, SessionCodec::encode($session));
        if (strlen($value) > self::CHUNK * self::CHUNKS) {
            throw new ZitadelSessionTooLargeException('The session does not fit into the cookies.');
        }
        $age = max(1, SessionCodec::endOfLife($session, $this->lifetime) - $this->clock->now()->getTimestamp());
        $cookies = [];
        $used = 0;
        if (strlen($value) <= self::CHUNK) {
            $cookies[] = $this->cookie($this->name, $value, $age);
        } else {
            foreach (str_split($value, self::CHUNK) as $part) {
                $cookies[] = $this->cookie($this->name . '.' . ++$used, $part, $age);
            }
            $cookies[] = $this->cookie($this->name, '', 0);
        }
        // A new login cannot know what an earlier one left in the browser, so it clears all.
        $last = $session->stored ? $session->chunks : self::CHUNKS;
        for ($i = $used + 1; $i <= $last; $i++) {
            $cookies[] = $this->cookie($this->name . '.' . $i, '', 0);
        }

        return $cookies;
    }

    #[\Override]
    public function end(ZitadelUserSession $session): array
    {
        return $this->cleared();
    }

    /** @return list<ZitadelCookie> */
    private function cleared(): array
    {
        $cookies = [$this->cookie($this->name, '', 0)];
        // Every part, so that a part of an earlier login cannot come back.
        for ($i = 1; $i <= self::CHUNKS; $i++) {
            $cookies[] = $this->cookie($this->name . '.' . $i, '', 0);
        }

        return $cookies;
    }

    private function cookie(string $name, string $value, int $maxAge): ZitadelCookie
    {
        return new ZitadelCookie($name, $value, $maxAge, $this->secure);
    }
}
