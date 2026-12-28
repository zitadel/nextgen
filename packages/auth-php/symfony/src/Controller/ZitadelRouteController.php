<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Controller;

use Symfony\Component\HttpFoundation\Request;
use Symfony\Component\HttpFoundation\Response;
use Zitadel\Auth\Middleware\ZitadelRouteHandler;
use Zitadel\Auth\Symfony\ZitadelRequestAdapter;
use Zitadel\Auth\ZitadelAuth;

/**
 * Serves the routes of the library: login, callback, the return from a logout, logout messages
 * and the proxy. The logout itself belongs to the firewall, which checks its CSRF token.
 *
 * @internal
 */
final readonly class ZitadelRouteController
{
    public function __construct(
        private ZitadelAuth $auth,
        private ZitadelRequestAdapter $adapter,
        private string $callbackPath = '/auth/callback',
    ) {}

    public function __invoke(Request $request): Response
    {
        $logout = ZitadelRouteHandler::base($this->callbackPath) . 'logout';
        if (rtrim($request->getPathInfo(), '/') === $logout) {
            throw new \LogicException(sprintf('Set `logout: { path: %s, enable_csrf: true }` on the firewall.', $logout));
        }

        return $this->adapter->toSymfony($this->auth->routes()->handle($this->adapter->toPsrWithBody($request)));
    }
}
