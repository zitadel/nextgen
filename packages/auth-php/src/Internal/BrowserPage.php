<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Guard\ZitadelRefuse;
use Zitadel\Auth\Session\ZitadelCookie;

/**
 * The page loads of a browser. Only such a request is sent to the login page; any other request
 * without a caller is refused with 401 and a challenge.
 *
 * @internal
 */
final class BrowserPage
{
    /**
     * A GET or HEAD without an `Authorization` header, whose `Accept` names `text/html`.
     */
    public static function of(ServerRequestInterface $request): bool
    {
        if (!in_array($request->getMethod(), ['GET', 'HEAD'], true) || $request->hasHeader('Authorization')) {
            return false;
        }
        foreach ($request->getHeader('Accept') as $accept) {
            foreach (explode(',', $accept) as $range) {
                if (strtolower(trim(explode(';', $range, 2)[0])) === 'text/html') {
                    return true;
                }
            }
        }

        return false;
    }

    /**
     * The refusal of a request without a caller. A browser page load gets it without a challenge,
     * every other request gets the Bearer challenge.
     *
     * @param list<ZitadelCookie> $cookies
     */
    public static function unauthenticated(ServerRequestInterface $request, array $cookies = []): ZitadelRefuse
    {
        $challenge = self::of($request) ? null : Binding::challenges([], null, [])[0];

        return new ZitadelRefuse(401, ZitadelErrorCode::LoginRequired, $challenge, cookies: $cookies);
    }
}
