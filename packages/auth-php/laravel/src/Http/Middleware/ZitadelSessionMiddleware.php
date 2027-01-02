<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel\Http\Middleware;

use Illuminate\Contracts\Config\Repository;
use Illuminate\Contracts\Debug\ExceptionHandler;
use Illuminate\Contracts\Foundation\Application;
use Illuminate\Http\Request;
use Symfony\Component\HttpFoundation\Response;
use Zitadel\Auth\Laravel\ZitadelRequestAdapter;
use Zitadel\Auth\Laravel\ZitadelServiceProvider;
use Zitadel\Auth\Proxy\ZitadelHostedProxy;
use Zitadel\Auth\Session\ZitadelUserSessionSourceInterface;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

/**
 * Loads and renews the session before the application handles the request. It runs for every
 * route, before Laravel reads the cookies.
 */
final readonly class ZitadelSessionMiddleware
{
    public function __construct(private Application $app, private ZitadelRequestAdapter $adapter) {}

    /** @param \Closure(Request): Response $next */
    public function handle(Request $request, \Closure $next): Response
    {
        if ($this->isOwnRoute($request)) {
            // An own source names its cookies only once it is built, and they must be known
            // before Laravel decrypts the cookies of the route.
            if ($this->hasOwnSource()) {
                $this->app->make(ZitadelAuth::class);
            }

            return $next($request);
        }
        if (!$this->mayHoldSession($request)) {
            return $next($request);
        }
        $auth = $this->app->make(ZitadelAuth::class);
        if ($auth->config->redirectUrl === null && !$auth->hosted) {
            return $next($request);
        }

        return $this->adapter->through($auth->sessionMiddleware(), $request, $this->rendered($next));
    }

    /**
     * Reports and renders an error of the application inside the session, so that the renewed
     * cookies of the session reach the browser with the error page.
     *
     * @param \Closure(Request): Response $next
     * @return \Closure(Request): Response
     */
    private function rendered(\Closure $next): \Closure
    {
        return function (Request $request) use ($next): Response {
            try {
                return $next($request);
            } catch (\Throwable $e) {
                $handler = $this->app->make(ExceptionHandler::class);
                $handler->report($e);

                return $handler->render($request, $e);
            }
        };
    }

    /** The library loads the session on its own routes, and a renewal there would undo a logout. */
    private function isOwnRoute(Request $request): bool
    {
        $path = rtrim($request->getPathInfo(), '/');
        $redirectUrl = $this->app->make(Repository::class)->get('zitadel.redirect_url');
        $own = [
            ZitadelServiceProvider::routePath($redirectUrl, 'login'),
            ZitadelServiceProvider::routePath($redirectUrl, 'logout'),
            ZitadelServiceProvider::routePath($redirectUrl, 'logout/callback'),
            ZitadelServiceProvider::routePath($redirectUrl, 'backchannel-logout'),
            ZitadelServiceProvider::callbackPath($redirectUrl),
        ];

        return in_array($path, $own, true) || str_starts_with($path, ZitadelHostedProxy::PATH . '/')
            || str_starts_with($path, ZitadelHostedProxy::WELL_KNOWN_PATH);
    }

    private function hasOwnSource(): bool
    {
        return $this->app->bound(ZitadelUserSessionSourceInterface::class) || $this->app->bound(ZitadelAuthOptions::class);
    }

    /** Without a cookie of a session nothing is resolved, so a health check needs no settings. */
    private function mayHoldSession(Request $request): bool
    {
        return $this->hasOwnSource() || array_any(
            array_keys($request->cookies->all()),
            static fn(int|string $name): bool => preg_match('/zitadel[-_]session/', (string) $name) === 1,
        );
    }
}
