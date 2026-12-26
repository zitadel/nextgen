<?php

declare(strict_types=1);

namespace Zitadel\Auth\Session;

use Psr\Clock\ClockInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Failure\ZitadelLoginRequiredException;
use Zitadel\Auth\Failure\ZitadelRenewalRefusedException;
use Zitadel\Auth\Failure\ZitadelTemporaryException;
use Zitadel\Auth\Failure\ZitadelTryAgainException;
use Zitadel\Auth\Grant\ZitadelRefreshGrant;
use Zitadel\Auth\Grant\ZitadelTokenRenewer;
use Zitadel\Auth\Grant\ZitadelTokenSet;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Internal\Telemetry;
use Zitadel\Auth\Telemetry\ZitadelAttributes;

/**
 * The operations on sessions. The session value itself never changes.
 */
final readonly class ZitadelSessions
{
    private const int RENEW_BEFORE_SECONDS = 30;
    private const int SLIDE_AFTER_SECONDS = 60;

    public function __construct(
        private ZitadelUserSessionSourceInterface $source,
        private ?ZitadelTokenRenewer $renewer,
        private ClockInterface $clock,
        private ?string $loginPath = null,
    ) {}

    public function load(ServerRequestInterface $request): ?ZitadelUserSession
    {
        return $this->source->load($request);
    }

    /** @return list<ZitadelCookie> */
    #[\NoDiscard]
    public function save(ZitadelUserSession $session): array
    {
        return $this->source->save($session);
    }

    /** @return list<ZitadelCookie> */
    #[\NoDiscard]
    public function end(ZitadelUserSession $session): array
    {
        return $this->source->end($session);
    }

    /**
     * Changes the active team. ZITADEL gives the tokens of another team only through a new login.
     *
     * @throws ZitadelLoginRequiredException when the team is another one
     */
    public function switchTeam(ZitadelUserSession $session, ZitadelTeamId $team): ZitadelUserSession
    {
        if ($session->team?->value === $team->value) {
            return $session;
        }
        throw new ZitadelLoginRequiredException($this->loginPath === null
            ? null
            : new \Uri\Rfc3986\Uri($this->loginPath . '?team=' . rawurlencode($team->value)));
    }

    /**
     * Loads the session, renews the token that is about to expire and slides the idle limit.
     *
     * @return array{?ZitadelUserSession, list<ZitadelCookie>} the session and the cookies to set
     */
    public function fresh(ServerRequestInterface $request): array
    {
        $session = $this->source->load($request);
        if ($session === null) {
            return [null, []];
        }
        $now = $this->clock->now()->getTimestamp();
        $save = $now - $session->lastUsed >= self::SLIDE_AFTER_SECONDS;
        $tokens = $session->tokens;
        if (
            $this->renewer !== null && $tokens->refreshToken !== null && $tokens->expiresAt !== null
            && $tokens->expiresAt - $now < self::RENEW_BEFORE_SECONDS
        ) {
            try {
                $session = $session->withTokens($this->renew(new ZitadelRefreshGrant($tokens->refreshToken)));
                $save = true;
            } catch (ZitadelRenewalRefusedException) {
                return $this->refused($session, $now);
            } catch (ZitadelTemporaryException $e) {
                $session = $session->withUnavailable($e);
            }
        }
        if (!$save) {
            return [$session, []];
        }
        $session = $session->withLastUsed($now);
        try {
            $cookies = $this->source->save($session);
        } catch (ZitadelLoginRequiredException) {
            return [null, []];
        }

        return [$session->withStored($session->chunks), $cookies];
    }

    /**
     * A store ends the session unless another request renewed it. A cookie is never deleted,
     * because another server can have renewed the login at the same moment.
     *
     * @return array{?ZitadelUserSession, list<ZitadelCookie>}
     */
    private function refused(ZitadelUserSession $session, int $now): array
    {
        if ($this->source instanceof ZitadelStoredSession) {
            $again = $this->source->reload($session->id);
            if ($again !== null && $again->tokens->refreshToken?->reveal() !== $session->tokens->refreshToken?->reveal()) {
                return [$again, []];
            }

            return [null, $this->source->end($session)];
        }
        $expires = $session->tokens->expiresAt ?? 0;
        if ($now < $expires) {
            return [$session, []];
        }
        if ($now < $expires + 60) {
            return [$session->withUnavailable(new ZitadelTryAgainException('The login is being renewed.')), []];
        }

        return [null, []];
    }

    private function renew(ZitadelRefreshGrant $grant): ZitadelTokenSet
    {
        return Telemetry::span(ZitadelAttributes::SPAN_SESSION_RENEW, [], function (\Closure $set) use ($grant): ZitadelTokenSet {
            $result = 'temporary_failure';
            try {
                $tokens = $this->renewer?->renew($grant) ?? throw new ZitadelRenewalRefusedException();
                $result = 'renewed';

                return $tokens;
            } catch (ZitadelRenewalRefusedException $e) {
                $result = 'refused';
                throw $e;
            } finally {
                $set(ZitadelAttributes::RENEWAL_RESULT, $result);
                Telemetry::count(ZitadelAttributes::METRIC_SESSION_RENEWALS, [ZitadelAttributes::RENEWAL_RESULT => $result]);
            }
        });
    }
}
