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
            $request = $request->withAttribute(ZitadelSessions::CHECKED, $checked);
        }
        if ($session !== null) {
            $request = $request->withAttribute(ZitadelUserSession::class, $session);
            try {
                $request = $request->withAttribute(ZitadelPrincipal::class, $session->principal($this->dialect));
            } catch (ZitadelTokenInvalidException) {
                // A guard refuses a session without a readable caller.
            }
        }
        $response = $handler->handle($request);
        // A cookie that the handler set wins, such as the one that a logout deletes.
        $set = array_map(
            static fn(string $line): string => explode('=', $line, 2)[0],
            $response->getHeader('Set-Cookie'),
        );

        return ZitadelCookie::apply(
            array_values(array_filter($cookies, static fn(ZitadelCookie $c): bool => !in_array($c->name, $set, true))),
            $response,
        );
    }

    private static function ownRoute(string $path): bool
    {
        return str_starts_with($path, ZitadelHostedProxy::PATH . '/') || str_starts_with($path, ZitadelHostedProxy::WELL_KNOWN_PATH)
            || rtrim($path, '/') === ZitadelRouteHandler::LOGOUT;
    }
}
