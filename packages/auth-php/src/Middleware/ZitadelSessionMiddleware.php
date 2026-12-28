<?php

declare(strict_types=1);

namespace Zitadel\Auth\Middleware;

use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\MiddlewareInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Dialect\ZitadelDialectInterface;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Failure\ZitadelTemporaryException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Failure\ZitadelTryAgainException;
use Zitadel\Auth\Internal\Caller;
use Zitadel\Auth\Port\ZitadelHttp;
use Zitadel\Auth\Proxy\ZitadelHostedProxy;
use Zitadel\Auth\Session\ZitadelCookie;
use Zitadel\Auth\Session\ZitadelSessions;
use Zitadel\Auth\Session\ZitadelUserSession;

/**
 * Loads and renews the session before the handler runs, and writes the cookies. In the hosted mode
 * it does not ask ZITADEL for the calls that the proxy passes on or for logout, and a session that
 * cannot be read does not stop a public page.
 */
final readonly class ZitadelSessionMiddleware implements MiddlewareInterface
{
    public function __construct(
        private ZitadelSessions $sessions,
        private ZitadelHttp $http,
        private ZitadelDialectInterface $dialect,
    ) {}

    #[\Override]
    public function process(ServerRequestInterface $request, RequestHandlerInterface $handler): ResponseInterface
    {
        $hosted = $this->sessions->hosted();
        // A caller that a guard passed stays, so the handler gets the one that was checked.
        $given = $request->getAttribute(ZitadelPrincipal::class);
        $approved = $given instanceof ZitadelPrincipal && Caller::approved($given)
            && !Caller::elsewhere($given, $this->sessions) ? $given : null;
        $request = $request
            ->withoutAttribute(ZitadelUserSession::class)
            ->withoutAttribute(ZitadelPrincipal::class)
            ->withoutAttribute(ZitadelSessions::CHECKED);
        if ($hosted && self::ownRoute($request->getUri()->getPath())) {
            return $handler->handle($request);
        }
        $checked = true;
        try {
            [$session, $cookies] = $this->sessions->fresh($request);
        } catch (ZitadelTemporaryException $e) {
            if (!$hosted) {
                return $this->http->responseFactory->createResponse(503)->withHeader('Retry-After', '5');
            }
            [$session, $cookies, $checked] = [null, [], $e];
        }
        if ($hosted) {
            $request = $request->withAttribute(ZitadelSessions::CHECKED, [$this->sessions, $checked]);
        }
        // In the minute after expiry another server can still be renewing.
        $usable = true;
        try {
            $session?->accessToken();
        } catch (ZitadelTryAgainException) {
            return ZitadelCookie::apply($cookies, $this->http->responseFactory->createResponse(503)->withHeader('Retry-After', '5'));
        } catch (ZitadelTemporaryException) {
            $usable = false;
        }
        $principal = null;
        try {
            if ($usable) {
                $principal = $session?->principal($this->dialect);
            }
        } catch (ZitadelTokenInvalidException) {
            // A guard refuses a session without a readable caller.
        }
        if ($session !== null && ($approved === null || ($principal !== null && Caller::same($approved, $principal)))) {
            $request = $request->withAttribute(ZitadelUserSession::class, $session);
        }
        $principal = $approved ?? $principal;
        if ($principal !== null) {
            $request = $request->withAttribute(ZitadelPrincipal::class, $principal);
        }
        $response = $handler->handle($request);
        return ZitadelCookie::apply(ZitadelCookie::unset($cookies, $response), $response);
    }

    private static function ownRoute(string $path): bool
    {
        return str_starts_with($path, ZitadelHostedProxy::PATH . '/') || str_starts_with($path, ZitadelHostedProxy::WELL_KNOWN_PATH)
            || rtrim($path, '/') === ZitadelRouteHandler::LOGOUT;
    }
}
