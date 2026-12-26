<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel\Http\Controllers;

use Illuminate\Auth\Events\Logout;
use Illuminate\Contracts\Events\Dispatcher;
use Illuminate\Http\Request;
use Psr\Http\Message\ServerRequestInterface;
use Symfony\Component\HttpFoundation\Response;
use Zitadel\Auth\Failure\ZitadelTemporaryException;
use Zitadel\Auth\Laravel\Auth\ZitadelUserResolverInterface;
use Zitadel\Auth\Laravel\ZitadelRequestAdapter;
use Zitadel\Auth\Middleware\ZitadelRouteHandler;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\ZitadelAuth;

/**
 * Serves the routes of the library: login, callback, logout, logout messages and the proxy.
 */
final readonly class ZitadelRouteController
{
    public function __construct(
        private ZitadelAuth $auth,
        private ZitadelRequestAdapter $adapter,
        private ZitadelUserResolverInterface $users,
        private Dispatcher $events,
    ) {}

    public function __invoke(Request $request): Response
    {
        $psr = $this->adapter->toPsrWithBody($request);
        $leaving = $this->leaving($psr);
        $response = $this->auth->routes()->handle($psr);
        if ($leaving !== null && $response->getStatusCode() === 303) {
            $this->announce($leaving);
        }

        return $this->adapter->toLaravel($response);
    }

    /** A resolver or a listener that fails must not keep the user logged in. */
    private function announce(ZitadelUserSession $session): void
    {
        try {
            $user = $this->users->resolve($session->principal($this->auth->options->dialect));
            $this->events->dispatch(new Logout('zitadel', $user));
        } catch (\Throwable $e) {
            $this->auth->services->logger->warning('The logout event was not sent.', ['exception' => $e]);
        }
    }

    /** The session that this request is about to end. */
    private function leaving(ServerRequestInterface $request): ?ZitadelUserSession
    {
        if ($request->getMethod() !== 'POST' || rtrim($request->getUri()->getPath(), '/') !== ZitadelRouteHandler::LOGOUT) {
            return null;
        }
        try {
            return $this->auth->sessions->load($request);
        } catch (ZitadelTemporaryException) {
            // The route handler answers this failure itself.
            return null;
        }
    }
}
