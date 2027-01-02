<?php

declare(strict_types=1);

namespace Zitadel\Auth\Guard;

use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Config\ZitadelSignInOptions;
use Zitadel\Auth\Dialect\ZitadelDialectInterface;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelTemporaryException;
use Zitadel\Auth\Internal\BrowserPage;
use Zitadel\Auth\Internal\Caller;
use Zitadel\Auth\Internal\CrossSite;
use Zitadel\Auth\Internal\SessionOwner;
use Zitadel\Auth\Login\ZitadelLogin;
use Zitadel\Auth\Login\ZitadelRedirect;
use Zitadel\Auth\Session\ZitadelCookie;
use Zitadel\Auth\Session\ZitadelSessions;
use Zitadel\Auth\Session\ZitadelUserSession;

/**
 * Needs a session. A page load of a browser, a GET or HEAD that accepts text/html without an
 * `Authorization` header, goes to the login page. Any other request without a session gets 401 with
 * a challenge. In the hosted mode the login page is one of the application, and it gets the
 * requested address as `next` and the sign-in options.
 */
final readonly class ZitadelLoginGuard implements ZitadelGuardInterface
{
    public function __construct(
        private ZitadelSessions $sessions,
        private ZitadelDialectInterface $dialect,
        private string $loginPath = '/auth/login',
        private ?ZitadelSignInOptions $signIn = null,
    ) {
        if ($signIn !== null && !$sessions->hosted()) {
            throw new ZitadelConfigInvalidException('signIn', 'is used by the hosted mode only');
        }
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
                return new ZitadelRefuse(503, $e->errorCode, headers: ['Retry-After' => '5'], previous: $e);
            }
        }
        if ($session === null) {
            return $this->loginPage($request, $cookies);
        }
        try {
            $session->accessToken();
        } catch (ZitadelTemporaryException $e) {
            return new ZitadelRefuse(503, $e->errorCode, headers: ['Retry-After' => '5'], previous: $e, cookies: $cookies);
        }

        $principal = $session->principal($this->dialect);
        Caller::own($principal, $this->sessions);

        return CrossSite::refusal($request, $cookies, $this->sessions->host($request))
            ?? new ZitadelProceed($principal, $session, $cookies);
    }

    /** @param list<ZitadelCookie> $cookies */
    private function loginPage(ServerRequestInterface $request, array $cookies): ZitadelRedirect|ZitadelRefuse
    {
        // Only a page load of a browser can go to the login page and come back.
        if (!BrowserPage::of($request)) {
            return BrowserPage::unauthenticated($request, $cookies);
        }
        if ($this->sessions->hosted()) {
            return $this->hosted($request, $cookies);
        }
        $path = $request->getUri()->getPath();
        $target = $path === '' ? '/' : $path;
        $query = $request->getUri()->getQuery();
        $target .= $query === '' ? '' : '?' . $query;

        return new ZitadelRedirect(new \Uri\Rfc3986\Uri(
            $this->loginPath . '?' . http_build_query(['return_to' => $target], '', '&', PHP_QUERY_RFC3986),
        ), $cookies);
    }

    /** @param list<ZitadelCookie> $cookies */
    private function hosted(ServerRequestInterface $request, array $cookies): ZitadelRedirect|ZitadelRefuse
    {
        $uri = $request->getUri();
        $query = $uri->getQuery();
        $page = ZitadelLogin::loginPageUrl($this->loginPath, $uri->getPath() . ($query === '' ? '' : '?' . $query), $this->signIn ?? new ZitadelSignInOptions());
        // The login page itself is behind this guard.
        if (rtrim($page->getRawPath(), '/') === rtrim($request->getUri()->getPath(), '/')) {
            $error = new ZitadelConfigInvalidException('loginPath', 'is behind a guard that sends to it');

            return new ZitadelRefuse(500, $error->errorCode, previous: $error);
        }

        return new ZitadelRedirect($page, $cookies);
    }
}
