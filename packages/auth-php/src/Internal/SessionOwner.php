<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Session\ZitadelSessions;
use Zitadel\Auth\Session\ZitadelUserSession;

/**
 * Keeps which instance loaded a session, so that a guard of another instance does not take it.
 *
 * @internal
 */
final class SessionOwner
{
    /** @var \WeakMap<ZitadelUserSession, \WeakReference<ZitadelSessions>>|null */
    private static ?\WeakMap $owners = null;

    public static function keep(ZitadelUserSession $session, ZitadelSessions $sessions): void
    {
        /** @var \WeakMap<ZitadelUserSession, \WeakReference<ZitadelSessions>> $owners */
        $owners = self::$owners ??= new \WeakMap();
        $owners[$session] = \WeakReference::create($sessions);
    }

    /**
     * The session of the request that `$sessions` may take. A session that no instance loaded,
     * such as one of a test, belongs to every instance.
     */
    public static function held(ServerRequestInterface $request, ?ZitadelSessions $sessions): ?ZitadelUserSession
    {
        // A request with a token is decided by the token alone, even with a session in its context.
        if (Binding::carriesToken($request)) {
            return null;
        }
        $session = $request->getAttribute(ZitadelUserSession::class);
        if (!$session instanceof ZitadelUserSession) {
            return null;
        }
        $owner = isset(self::$owners[$session]) ? self::$owners[$session]->get() : null;

        return $owner === null || $sessions === null || $owner === $sessions ? $session : null;
    }
}
