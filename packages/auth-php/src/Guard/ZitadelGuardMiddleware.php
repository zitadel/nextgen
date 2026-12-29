<?php

declare(strict_types=1);

namespace Zitadel\Auth\Guard;

use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\MiddlewareInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Internal\AfterLogin;
use Zitadel\Auth\Internal\Caller;
use Zitadel\Auth\Internal\SecureCookies;
use Zitadel\Auth\Internal\Telemetry;
use Zitadel\Auth\Login\ZitadelRedirect;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Session\ZitadelCookie;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Telemetry\ZitadelAttributes;

/**
 * Turns any guard into PSR-15 middleware. It is the only place that writes a result.
 *
 * The handler reads the caller from the request attributes `ZitadelPrincipal::class` and
 * `ZitadelUserSession::class`.
 */
final readonly class ZitadelGuardMiddleware implements MiddlewareInterface
{
    public function __construct(private ZitadelGuardInterface $guard, private ZitadelHttpClient $http) {}

    #[\Override]
    public function process(ServerRequestInterface $request, RequestHandlerInterface $handler): ResponseInterface
    {
        $decided = $this->decide($request);
        // Middleware that runs after each other is one chain, so it approves one caller.
        $earlier = $request->getAttribute(Caller::FIRST);
        $user = $request->getAttribute(Caller::USER);
        if (
            $decided instanceof ZitadelProceed && $decided->principal !== null
            && ($earlier instanceof ZitadelPrincipal
                ? !Caller::same($earlier, $decided->principal)
                : $user instanceof ZitadelUserId && $user->value !== $decided->principal->id->value)
        ) {
            $decided = new ZitadelRefuse(403, ZitadelErrorCode::PermissionMissing, headers: $decided->headers, cookies: $decided->cookies);
        }
        $result = SecureCookies::of($decided, $request);
        if ($result instanceof ZitadelRedirect) {
            return $result->toResponse($this->http->responseFactory);
        }
        if ($result instanceof ZitadelRefuse) {
            return $result->toResponse($this->http->responseFactory, $this->http->streamFactory);
        }
        if ($result->principal !== null) {
            if (!$earlier instanceof ZitadelPrincipal) {
                $request = $request->withAttribute(Caller::FIRST, $result->principal);
            }
            // A caller of a token is not the user of a session cookie.
            $request = $request->withAttribute(ZitadelPrincipal::class, $result->principal)
                ->withoutAttribute(ZitadelUserSession::class);
        }
        if ($result->session !== null) {
            $request = $request->withAttribute(ZitadelUserSession::class, $result->session);
        }
        $response = $handler->handle($request);
        foreach ($result->headers as $name => $value) {
            $response = $response->withAddedHeader($name, $value);
        }

        return ZitadelCookie::apply(ZitadelCookie::unset($result->cookies, $response), $response);
    }

    private function decide(ServerRequestInterface $request): ZitadelProceed|ZitadelRedirect|ZitadelRefuse
    {
        // The name of the guard that was asked for, not of the login in front of it.
        $name = new \ReflectionClass($this->guard instanceof AfterLogin ? $this->guard->guard : $this->guard)->getShortName();

        return Telemetry::span(
            ZitadelAttributes::SPAN_GUARD_DECIDE,
            [ZitadelAttributes::GUARD_NAME => $name],
            function (\Closure $set) use ($request, $name): ZitadelProceed|ZitadelRedirect|ZitadelRefuse {
                $result = $this->guard->decide($request);
                $outcome = match (true) {
                    $result instanceof ZitadelProceed => 'proceed',
                    $result instanceof ZitadelRedirect => 'redirect',
                    default => 'refuse',
                };
                $set(ZitadelAttributes::GUARD_RESULT, $outcome);
                if ($result instanceof ZitadelRefuse) {
                    $set(ZitadelAttributes::ERROR_CODE, $result->errorCode->value);
                }
                Telemetry::count(
                    ZitadelAttributes::METRIC_GUARD_RESULTS,
                    [ZitadelAttributes::GUARD_NAME => $name, ZitadelAttributes::GUARD_RESULT => $outcome],
                );

                return $result;
            },
        );
    }
}
