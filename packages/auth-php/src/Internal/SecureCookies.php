<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Guard\ZitadelProceed;
use Zitadel\Auth\Guard\ZitadelRefuse;
use Zitadel\Auth\Login\ZitadelRedirect;
use Zitadel\Auth\Session\ZitadelCookie;

/**
 * The cookies that a guard writes are `Secure`, except on the own machine.
 *
 * @internal
 */
final class SecureCookies
{
    /**
     * @template T of ZitadelProceed|ZitadelRedirect|ZitadelRefuse
     * @param T $result
     * @return ($result is ZitadelProceed ? ZitadelProceed : ($result is ZitadelRedirect ? ZitadelRedirect : ZitadelRefuse))
     */
    public static function of(
        ZitadelProceed|ZitadelRedirect|ZitadelRefuse $result,
        ServerRequestInterface $request,
    ): ZitadelProceed|ZitadelRedirect|ZitadelRefuse {
        if ($result->cookies === [] || self::ownMachine($request)) {
            return $result;
        }
        $cookies = array_map(
            static fn(ZitadelCookie $c): ZitadelCookie => new ZitadelCookie($c->name, $c->value, $c->maxAge),
            $result->cookies,
        );

        return match (true) {
            $result instanceof ZitadelProceed => new ZitadelProceed($result->principal, $result->session, $cookies, $result->headers),
            $result instanceof ZitadelRedirect => new ZitadelRedirect($result->location, $cookies),
            default => new ZitadelRefuse($result->status, $result->errorCode, $result->challenge, $result->problem, $result->headers, $result->previous, $cookies, $result->alternatives),
        };
    }

    private static function ownMachine(ServerRequestInterface $request): bool
    {
        $host = $request->hasHeader('Host') ? $request->getHeaderLine('Host') : $request->getUri()->getHost();
        $host = strtolower((string) preg_replace('/:[0-9]*$/D', '', $host));

        // A browser sends a cookie without TLS to the whole loopback network.
        return Address::isLoopback($host) || str_ends_with($host, '.localhost')
            || preg_match('/^127(\.\d{1,3}){3}$/D', $host) === 1;
    }
}
