<?php

declare(strict_types=1);

namespace Zitadel\Auth\Guard;

use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Dialect\ZitadelDialectInterface;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Failure\ZitadelTemporaryException;
use Zitadel\Auth\Internal\CrossSite;
use Zitadel\Auth\Internal\SessionOwner;
use Zitadel\Auth\Login\ZitadelLogin;
use Zitadel\Auth\Login\ZitadelRedirect;
use Zitadel\Auth\Session\ZitadelSessions;
use Zitadel\Auth\Session\ZitadelUserSession;

/**
 * Keeps signed-in users away from a page for signed-out users, unless the login page has work to
 * finish for them. A session of the hosted mode that could not be checked passes.
 */
final readonly class ZitadelSignedOutGuard implements ZitadelGuardInterface
{
    private string $redirectTo;

    /**
     * @param string $redirectTo a path of this site for signed-in users
     * @throws ZitadelConfigInvalidException when `redirectTo` is not such a path
     */
    public function __construct(
        private ZitadelSessions $sessions,
        private ZitadelDialectInterface $dialect,
        string $redirectTo = '/',
    ) {
        $this->redirectTo = ZitadelAuthConfig::parseLocalPath($redirectTo === '' ? '/' : $redirectTo)
            ?? throw new ZitadelConfigInvalidException('redirectTo', 'must be a path of this site');
    }

    #[\Override]
    public function decide(ServerRequestInterface $request): ZitadelProceed|ZitadelRedirect|ZitadelRefuse
    {
        $cookies = [];
        $session = SessionOwner::held($request, $this->sessions);
        if (!$session instanceof ZitadelUserSession) {
            try {
                [$session, $cookies] = $this->sessions->fresh($request);
            } catch (ZitadelTemporaryException $e) {
                if ($e instanceof ZitadelServerUnavailableException && $this->sessions->hosted()) {
                    return new ZitadelProceed();
                }

                return new ZitadelRefuse(503, $e->errorCode, headers: ['Retry-After' => '5'], previous: $e);
            }
        }
        if ($session === null) {
            return new ZitadelProceed(cookies: $cookies);
        }
        try {
            $session->accessToken();
        } catch (ZitadelTemporaryException $e) {
            if ($e instanceof ZitadelServerUnavailableException && $this->sessions->hosted()) {
                return new ZitadelProceed(cookies: $cookies);
            }

            return new ZitadelRefuse(503, $e->errorCode, headers: ['Retry-After' => '5'], previous: $e, cookies: $cookies);
        }
        if (ZitadelLogin::pendingSignIn($request->getUri()->getQuery())) {
            return CrossSite::refusal($request, $cookies, $this->sessions->host($request))
                ?? new ZitadelProceed($session->principal($this->dialect), $session, $cookies);
        }
        $target = new \Uri\Rfc3986\Uri($this->redirectTo);
        if (rtrim($target->getRawPath(), '/') === rtrim($request->getUri()->getPath(), '/')) {
            $error = new ZitadelConfigInvalidException('redirectTo', 'is the page of this guard');

            return new ZitadelRefuse(500, $error->errorCode, previous: $error, cookies: $cookies);
        }

        return new ZitadelRedirect($target, $cookies);
    }
}
