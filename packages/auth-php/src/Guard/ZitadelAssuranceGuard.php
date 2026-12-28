<?php

declare(strict_types=1);

namespace Zitadel\Auth\Guard;

use Psr\Clock\ClockInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelChallenge;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Internal\CrossSite;
use Zitadel\Auth\Login\ZitadelLogin;
use Zitadel\Auth\Login\ZitadelLoginStartOptions;
use Zitadel\Auth\Login\ZitadelRedirect;
use Zitadel\Auth\Session\ZitadelSessions;
use Zitadel\Auth\Session\ZitadelUserSession;

/**
 * Needs a stronger or newer login. A browser with a session goes to a new login, every other caller
 * gets the challenge of RFC 9470.
 */
final readonly class ZitadelAssuranceGuard implements ZitadelGuardInterface
{
    /** @param list<string> $mfaAcrValues */
    public function __construct(
        private ZitadelAssurance $assurance,
        private ClockInterface $clock,
        private array $mfaAcrValues = ['mfa'],
        private int $leeway = 60,
        private ?ZitadelLogin $login = null,
        private ?ZitadelSessions $sessions = null,
    ) {
        // Without a demand every login would pass, which is a mistake of the application.
        if (!$assurance->mfa && $assurance->acr === [] && $assurance->maxAgeSeconds === null) {
            throw new ZitadelConfigInvalidException('assurance', 'must ask for something');
        }
    }

    #[\Override]
    public function decide(ServerRequestInterface $request): ZitadelProceed|ZitadelRedirect|ZitadelRefuse
    {
        $principal = $request->getAttribute(ZitadelPrincipal::class);
        if (!$principal instanceof ZitadelPrincipal) {
            return new ZitadelRefuse(401, ZitadelErrorCode::LoginRequired);
        }
        $refused = CrossSite::ofSession($request, $this->sessions?->host($request));
        if ($refused !== null) {
            return $refused;
        }
        $met = $this->assurance->isMet(
            $principal->acr,
            $principal->amr,
            $principal->authTime,
            $this->clock->now()->getTimestamp(),
            $this->mfaAcrValues,
            $this->leeway,
        );
        if ($met) {
            return new ZitadelProceed();
        }
        if (
            $this->login !== null
            && $request->getAttribute(ZitadelUserSession::class) instanceof ZitadelUserSession
            && in_array($request->getMethod(), ['GET', 'HEAD'], true)
        ) {
            return $this->newLogin($this->login, $request);
        }
        $parameters = ['error' => 'insufficient_user_authentication'];
        $acr = $this->assurance->acr !== [] ? $this->assurance->acr : ($this->assurance->mfa ? $this->mfaAcrValues : []);
        if ($acr !== []) {
            $parameters['acr_values'] = implode(' ', $acr);
        }
        if ($this->assurance->maxAgeSeconds !== null) {
            $parameters['max_age'] = (string) $this->assurance->maxAgeSeconds;
        }

        return new ZitadelRefuse(401, ZitadelErrorCode::AssuranceRequired, new ZitadelChallenge('Bearer', $parameters));
    }

    private function newLogin(ZitadelLogin $login, ServerRequestInterface $request): ZitadelRedirect|ZitadelRefuse
    {
        $path = $request->getUri()->getPath();
        $query = $request->getUri()->getQuery();
        $returnTo = ($path === '' ? '/' : $path) . ($query === '' ? '' : '?' . $query);
        try {
            return $login->start(new ZitadelLoginStartOptions(returnTo: $returnTo, assurance: $this->assurance), $request);
        } catch (ZitadelAuthException $e) {
            return $e instanceof ZitadelConfigInvalidException
                ? new ZitadelRefuse(500, $e->errorCode, previous: $e)
                : new ZitadelRefuse(503, $e->errorCode, headers: ['Retry-After' => '5'], previous: $e);
        }
    }
}
