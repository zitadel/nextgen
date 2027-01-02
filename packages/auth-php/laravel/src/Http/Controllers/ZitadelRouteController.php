<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel\Http\Controllers;

use Illuminate\Auth\Events\Logout;
use Illuminate\Contracts\Config\Repository;
use Illuminate\Contracts\Events\Dispatcher;
use Illuminate\Contracts\Foundation\Application;
use Illuminate\Http\Request;
use Psr\Http\Message\ServerRequestInterface;
use Symfony\Component\HttpFoundation\Response;
use Zitadel\Auth\Failure\ZitadelTemporaryException;
use Zitadel\Auth\Laravel\Auth\ZitadelUserResolverInterface;
use Zitadel\Auth\Laravel\ZitadelRequestAdapter;
use Zitadel\Auth\Laravel\ZitadelServiceProvider;
use Zitadel\Auth\Middleware\ZitadelRouteHandler;
use Zitadel\Auth\Resource\ZitadelProtectedResource;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\ZitadelAuth;

/**
 * Serves the routes of the library: login, callback, logout, logout messages and the proxy.
 *
 * @internal
 */
final readonly class ZitadelRouteController
{
    public function __construct(
        private ZitadelAuth $auth,
        private ZitadelRequestAdapter $adapter,
        private ZitadelUserResolverInterface $users,
        private Dispatcher $events,
        private Repository $config,
        private Application $app,
    ) {}

    public function __invoke(Request $request): Response
    {
        if (str_starts_with($request->getPathInfo(), '/.well-known/oauth-protected-resource')) {
            return $this->metadata($request);
        }
        $psr = $this->adapter->toPsrWithBody($request);
        $leaving = $this->leaving($psr);
        if ($this->auth->hosted && rtrim($psr->getUri()->getPath(), '/') === ZitadelServiceProvider::routePath($this->config->get('zitadel.redirect_url'), 'logout')) {
            $psr = $psr->withUri($psr->getUri()->withPath(ZitadelRouteHandler::LOGOUT));
        }
        $response = $this->auth->routes()->handle($psr);
        if ($leaving !== null && $response->getStatusCode() === 303) {
            $this->announce($leaving);
        }

        return $this->adapter->toLaravel($response);
    }

    private function metadata(Request $request): Response
    {
        $names = array_keys((array) $this->config->get('zitadel.resources', []));
        foreach ($names as $name) {
            $resource = ZitadelServiceProvider::protectedApi($this->app, (string) $name);
            if ($resource instanceof ZitadelProtectedResource && new \Uri\Rfc3986\Uri($resource->metadataUrl)->getRawPath() === $request->getPathInfo()) {
                $http = $this->auth->services->http;

                return $this->adapter->toLaravel($resource->document()->toResponse($http->responseFactory, $http->streamFactory));
            }
        }

        return new Response(status: 404);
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

    /**
     * The session that this request is about to end. In the hosted mode ZITADEL is not asked, so
     * that logout works when it does not answer.
     */
    private function leaving(ServerRequestInterface $request): ?ZitadelUserSession
    {
        if ($this->auth->hosted || $request->getMethod() !== 'POST' || rtrim($request->getUri()->getPath(), '/') !== ZitadelServiceProvider::routePath($this->config->get('zitadel.redirect_url'), 'logout')) {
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
