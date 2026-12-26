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
use Zitadel\Auth\Session\ZitadelCookie;
use Zitadel\Auth\Session\ZitadelSessions;
use Zitadel\Auth\Session\ZitadelUserSession;

/**
 * Loads and renews the session before the handler runs, and writes the cookies.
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
        try {
            [$session, $cookies] = $this->sessions->fresh($request);
        } catch (ZitadelTemporaryException) {
            return $this->http->responseFactory->createResponse(503)->withHeader('Retry-After', '5');
        }
        $request = $request
            ->withoutAttribute(ZitadelUserSession::class)
            ->withoutAttribute(ZitadelPrincipal::class);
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
}
