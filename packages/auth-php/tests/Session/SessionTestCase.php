<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Session;

use Zitadel\Auth\Config\ZitadelLifetime;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Credential\ZitadelRefreshToken;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Grant\ZitadelTokenSet;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelServerSessionId;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Session\ZitadelCookieSession;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Tests\AuthTestCase;

/**
 * One login and the sources that keep it.
 */
abstract class SessionTestCase extends AuthTestCase
{
    protected function sealer(): ZitadelSealer
    {
        return new ZitadelSealer([new ZitadelSecret(str_repeat('s', 32))]);
    }

    protected function lifetime(): ZitadelLifetime
    {
        return new ZitadelLifetime(new \DateInterval('PT1H'), new \DateInterval('PT4H'));
    }

    protected function cookieSource(): ZitadelCookieSession
    {
        return new ZitadelCookieSession($this->sealer(), $this->lifetime(), $this->clock);
    }

    /**
     * A login of now, whose access token lasts ten minutes.
     *
     * @param list<non-empty-string> $scopes
     * @param array<string, mixed> $claims
     * @param list<string> $amr
     */
    protected function session(array $scopes = [], array $claims = [], array $amr = [], ?ZitadelUserId $actor = null): ZitadelUserSession
    {
        $now = $this->clock->now()->getTimestamp();

        return new ZitadelUserSession(
            id: new ZitadelSessionId('s1'),
            userId: new ZitadelUserId('ada'),
            tokens: new ZitadelTokenSet(
                new ZitadelAccessToken('access-old'),
                $now + 600,
                new ZitadelRefreshToken('refresh-old'),
                scopes: array_map(static fn(string $s): ZitadelScope => new ZitadelScope($s), $scopes),
            ),
            createdAt: $now,
            lastUsed: $now,
            clock: $this->clock,
            serverSessionId: new ZitadelServerSessionId('z1'),
            claims: new ZitadelClaims($claims === [] ? ['auth_time' => $now] : $claims),
            amr: $amr,
            actor: $actor,
        );
    }
}
