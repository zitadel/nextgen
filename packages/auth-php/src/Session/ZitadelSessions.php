<?php

declare(strict_types=1);

namespace Zitadel\Auth\Session;

use Psr\Clock\ClockInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Config\ZitadelSignInOptions;
use Zitadel\Auth\Failure\ZitadelLoginRequiredException;
use Zitadel\Auth\Failure\ZitadelRenewalRefusedException;
use Zitadel\Auth\Failure\ZitadelTemporaryException;
use Zitadel\Auth\Failure\ZitadelTryAgainException;
use Zitadel\Auth\Grant\ZitadelRefreshGrant;
use Zitadel\Auth\Grant\ZitadelTokenRenewer;
use Zitadel\Auth\Grant\ZitadelTokenSet;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Internal\Binding;
use Zitadel\Auth\Internal\SessionOwner;
use Zitadel\Auth\Internal\Telemetry;
use Zitadel\Auth\Login\ZitadelLogin;
use Zitadel\Auth\Telemetry\ZitadelAttributes;

/**
 * The operations on sessions. The session value itself never changes.
 */
final readonly class ZitadelSessions
{
    private const int RENEW_BEFORE_SECONDS = 30;
    private const int SLIDE_AFTER_SECONDS = 60;

    /**
     * The request attribute that the session middleware of the hosted mode sets: true, or why the
     * session could not be read. ZITADEL is then not asked again for the same request.
     *
     * @internal
     */
    public const string CHECKED = 'zitadel.session.checked';

    public function __construct(
        private ZitadelUserSessionSourceInterface $source,
        private ?ZitadelTokenRenewer $renewer,
        private ClockInterface $clock,
        private ?string $loginPath = null,
        private ?ZitadelSignInOptions $signIn = null,
    ) {}

    /** True when ZITADEL holds the session and the web components log the user in. */
    public function hosted(): bool
    {
        return $this->source instanceof ZitadelHostedSession;
    }

    /**
     * The host under which the browser reaches a hosted application, or null for another one.
     *
     * @internal
     */
    public function host(ServerRequestInterface $request): ?string
    {
        return $this->source instanceof ZitadelHostedSession ? $this->source->origin($request)[1] : null;
    }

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
        if ($this->hosted() && $this->loginPath !== null) {
            $options = $this->signIn ?? new ZitadelSignInOptions();
            $page = ZitadelLogin::loginPageUrl($this->loginPath, '/', new ZitadelSignInOptions($options->accountName, $options->flowPurpose, $team->value));
            throw new ZitadelLoginRequiredException($page);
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
        if (Binding::carriesToken($request)) {
            return [null, []];
        }
        $found = $this->opened($request);
        if ($found[0] !== null) {
            SessionOwner::keep($found[0], $this);
        }

        return $found;
    }

    /** @return array{?ZitadelUserSession, list<ZitadelCookie>} */
    private function opened(ServerRequestInterface $request): array
    {
        if ($this->source instanceof ZitadelHostedSession) {
            $mark = $request->getAttribute(self::CHECKED);
            $checked = is_array($mark) && ($mark[0] ?? null) === $this ? ($mark[1] ?? null) : null;
            if ($checked instanceof ZitadelTemporaryException) {
                throw $checked;
            }
            if ($checked === true) {
                return [SessionOwner::held($request, $this), []];
            }

            return $this->source->probe($request);
        }
        $session = $this->source->load($request);
        if ($session === null) {
            return [null, $this->lapsed($request)];
        }
        $now = $this->clock->now()->getTimestamp();
        $save = $now - $session->lastUsed >= self::SLIDE_AFTER_SECONDS;
        $tokens = $session->tokens;
        // Nothing can renew it, so the login ends with its token.
        if ($tokens->refreshToken === null && $tokens->expiresAt !== null && $tokens->expiresAt <= $now) {
            return [null, []];
        }
        if (
            $this->renewer !== null && $tokens->refreshToken !== null && $tokens->expiresAt !== null
            && $tokens->expiresAt - $now < self::RENEW_BEFORE_SECONDS
        ) {
            try {
                $renewed = $this->renew(new ZitadelRefreshGrant($tokens->refreshToken));
                // An answer without a scope keeps the granted scopes.
                $session = $session->withTokens($renewed->scopes !== [] ? $renewed : new ZitadelTokenSet(
                    $renewed->accessToken,
                    $renewed->expiresAt,
                    $renewed->refreshToken,
                    $renewed->idToken,
                    $tokens->scopes,
                ));
                $save = true;
            } catch (ZitadelRenewalRefusedException) {
                return $this->refused($session, $now);
            } catch (ZitadelTemporaryException $e) {
                // The old tokens are not written back, since another server may have renewed the login.
                return [$session->withUnavailable($e), []];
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
     * The cookies that clear a session the library refused because it is past its idle or maximum
     * life. The cookies of another source are never cleared.
     *
     * @return list<ZitadelCookie>
     */
    private function lapsed(ServerRequestInterface $request): array
    {
        return match (true) {
            $this->source instanceof ZitadelCookieSession => $this->source->lapsed($request),
            $this->source instanceof ZitadelStoredSession => $this->source->lapsed($request),
            default => [],
        };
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
