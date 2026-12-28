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
    /**
     * True when the browser says that a page of another origin sent the request.
     *
     * @param string|null $host the host under which the browser reaches the application, by
     *                          default that of the request
     */
    public static function sent(ServerRequestInterface $request, ?string $host = null): bool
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
        $host ??= $request->getHeaderLine('Host');
        $host = $host !== '' ? $host : $request->getUri()->getAuthority();

        return $uri === null || strcasecmp(
            $uri->getRawHost() . ($uri->getPort() === null ? '' : ':' . $uri->getPort()),
            $host,
        ) !== 0;
    }

    /**
     * As `sent()`, for an application with a fixed public address: an `Origin` must be its origin.
     */
    public static function foreign(ServerRequestInterface $request, \Uri\Rfc3986\Uri $app): bool
    {
        $site = $request->getHeaderLine('Sec-Fetch-Site');
        if ($site !== '' && $site !== 'same-origin' && $site !== 'none') {
            return true;
        }
        $origin = $request->getHeaderLine('Origin');
        if ($origin === '') {
            return false;
        }
        $uri = \Uri\Rfc3986\Uri::parse($origin);
        $default = $app->getScheme() === 'http' ? 80 : 443;

        return $uri === null || $uri->getScheme() !== $app->getScheme()
            || strcasecmp((string) $uri->getRawHost(), (string) $app->getRawHost()) !== 0
            || ($uri->getPort() ?? $default) !== ($app->getPort() ?? $default);
    }

    /** True for such a request that can change something. GET, HEAD and OPTIONS pass. */
    public static function writes(ServerRequestInterface $request, ?string $host = null): bool
    {
        return !in_array($request->getMethod(), ['GET', 'HEAD', 'OPTIONS'], true) && self::sent($request, $host);
    }

    /**
     * The answer for a caller who comes from a session, or null when the request can go on.
     *
     * @param list<ZitadelCookie> $cookies
     */
    public static function refusal(ServerRequestInterface $request, array $cookies = [], ?string $host = null): ?ZitadelRefuse
    {
        return self::writes($request, $host) ? new ZitadelRefuse(403, ZitadelErrorCode::PermissionMissing, cookies: $cookies) : null;
    }

    /** As `refusal()`, for a guard that judges the caller that the request already carries. */
    public static function ofSession(ServerRequestInterface $request, ?string $host = null): ?ZitadelRefuse
    {
        return $request->getAttribute(ZitadelUserSession::class) instanceof ZitadelUserSession ? self::refusal($request, host: $host) : null;
    }
}
