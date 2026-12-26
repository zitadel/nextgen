<?php

declare(strict_types=1);

namespace Zitadel\Auth\Guard;

use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Dialect\ZitadelDialectInterface;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelTemporaryException;
use Zitadel\Auth\Login\ZitadelRedirect;
use Zitadel\Auth\Session\ZitadelSessions;
use Zitadel\Auth\Session\ZitadelUserSession;

/**
 * Needs a session. A browser that reads a page goes to the login page, every other request gets 401.
 */
final readonly class ZitadelLoginGuard implements ZitadelGuardInterface
{
    public function __construct(
        private ZitadelSessions $sessions,
        private ZitadelDialectInterface $dialect,
        private string $loginPath = '/auth/login',
    ) {}

    #[\Override]
    public function decide(ServerRequestInterface $request): ZitadelProceed|ZitadelRedirect|ZitadelRefuse
    {
        $cookies = [];
        $session = $request->getAttribute(ZitadelUserSession::class);
        if (!$session instanceof ZitadelUserSession) {
            try {
                [$session, $cookies] = $this->sessions->fresh($request);
            } catch (ZitadelTemporaryException $e) {
                return new ZitadelRefuse(503, $e->errorCode, headers: ['Retry-After' => '5'], previous: $e);
            }
        }
        if ($session === null) {
            $navigation = $request->getMethod() === 'GET' && str_contains($request->getHeaderLine('Accept'), 'text/html');
            if (!$navigation) {
                return new ZitadelRefuse(401, ZitadelErrorCode::LoginRequired);
            }
            $path = $request->getUri()->getPath();
            $target = $path === '' ? '/' : $path;
            $query = $request->getUri()->getQuery();
            $target .= $query === '' ? '' : '?' . $query;

            return new ZitadelRedirect(new \Uri\Rfc3986\Uri(
                $this->loginPath . '?' . http_build_query(['return_to' => $target], '', '&', PHP_QUERY_RFC3986),
            ));
        }

        return new ZitadelProceed($session->principal($this->dialect), $session, $cookies);
    }
}
