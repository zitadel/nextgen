<?php

declare(strict_types=1);

namespace Zitadel\Auth\Login;

use Psr\Clock\ClockInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Session\ZitadelCookie;

/**
 * Keeps up to five login attempts in one sealed cookie, so logins in two tabs both succeed.
 *
 * @internal
 */
final readonly class ZitadelAttemptCookie
{
    private const int MAX = 5;
    private const int MAX_LENGTH = 4000;
    private const string PURPOSE = 'attempt';

    public string $name;

    public function __construct(
        private ZitadelSealer $sealer,
        private ClockInterface $clock,
        private bool $secure = true,
    ) {
        $this->name = ($secure ? '__Host-' : '') . 'zitadel-attempt';
    }

    /**
     * The attempts that are still valid.
     *
     * @return list<ZitadelLoginAttempt>
     */
    public function read(ServerRequestInterface $request): array
    {
        $value = ZitadelCookie::read($request, $this->name);
        if ($value === null) {
            return [];
        }
        try {
            $list = json_decode($this->sealer->open(self::PURPOSE, $value), true, 16);
        } catch (ZitadelTokenInvalidException) {
            return [];
        }
        $now = $this->clock->now()->getTimestamp();
        $attempts = [];
        foreach (is_array($list) ? $list : [] as $entry) {
            $attempt = is_array($entry) ? ZitadelLoginAttempt::fromArray($entry) : null;
            if ($attempt !== null && $attempt->createdAt + ZitadelLoginAttempt::LIFE_SECONDS > $now) {
                $attempts[] = $attempt;
            }
        }

        return $attempts;
    }

    /**
     * Seals the newest attempts. An empty list clears the cookie.
     *
     * @param list<ZitadelLoginAttempt> $attempts
     */
    #[\NoDiscard]
    public function write(array $attempts): ZitadelCookie
    {
        // Older attempts are dropped until the cookie fits the browser limit.
        for ($list = array_slice($attempts, -self::MAX); $list !== []; $list = array_slice($list, 1)) {
            $value = $this->sealer->seal(self::PURPOSE, Json::encode(
                array_map(static fn(ZitadelLoginAttempt $a): array => $a->toArray(), $list),
            ));
            if (strlen($value) <= self::MAX_LENGTH) {
                return new ZitadelCookie($this->name, $value, ZitadelLoginAttempt::LIFE_SECONDS, $this->secure);
            }
        }

        return new ZitadelCookie($this->name, '', 0, $this->secure);
    }
}
