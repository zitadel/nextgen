<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Guard\ZitadelRefuse;
use Zitadel\Auth\Session\ZitadelCookie;
use Zitadel\Auth\Session\ZitadelUserSession;

/**
 * Refuses a write that a browser sends for another origin. A browser adds the cookie of a session
 * by itself, so the cookie alone does not show that the application asked.
 *
 * @internal
 */
final class CrossSite
{
    /** True when the browser says that a page of another origin sent the request. */
    public static function sent(ServerRequestInterface $request): bool
    {
        $site = $request->getHeaderLine('Sec-Fetch-Site');
        if ($site !== '') {
            return $site !== 'same-origin' && $site !== 'none';
        }
        $origin = $request->getHeaderLine('Origin');
        if ($origin === '') {
            return false;
        }
        $uri = \Uri\Rfc3986\Uri::parse($origin);
        $host = $request->getHeaderLine('Host');
        $host = $host !== '' ? $host : $request->getUri()->getAuthority();

        return $uri === null || strcasecmp(
            $uri->getRawHost() . ($uri->getPort() === null ? '' : ':' . $uri->getPort()),
            $host,
        ) !== 0;
    }

    /** True for such a request that can change something. GET, HEAD and OPTIONS pass. */
    public static function writes(ServerRequestInterface $request): bool
    {
        return !in_array($request->getMethod(), ['GET', 'HEAD', 'OPTIONS'], true) && self::sent($request);
    }

    /**
     * The answer for a caller who comes from a session, or null when the request can go on.
     *
     * @param list<ZitadelCookie> $cookies
     */
    public static function refusal(ServerRequestInterface $request, array $cookies = []): ?ZitadelRefuse
    {
        return self::writes($request) ? new ZitadelRefuse(403, ZitadelErrorCode::PermissionMissing, cookies: $cookies) : null;
    }

    /** As `refusal()`, for a guard that judges the caller that the request already carries. */
    public static function ofSession(ServerRequestInterface $request): ?ZitadelRefuse
    {
        return $request->getAttribute(ZitadelUserSession::class) instanceof ZitadelUserSession ? self::refusal($request) : null;
    }
}
