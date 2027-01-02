<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Session\ZitadelSessions;

/**
 * Guards that run one after the other approve one caller.
 *
 * @internal
 */
final class Caller
{
    /** The request attribute with the first caller of the request. Nothing removes it. */
    public const string FIRST = self::class;

    /** The request attribute with the user of the first session that named no caller. */
    public const string USER = self::class . '.user';

    /** @var \WeakMap<ZitadelPrincipal, \WeakReference<object>>|null */
    private static ?\WeakMap $owners = null;

    private static ?\stdClass $sessionless = null;

    /** Keeps the instance of the resource guard that found the caller. */
    public static function own(ZitadelPrincipal $principal, ?ZitadelSessions $sessions): void
    {
        /** @var \WeakMap<ZitadelPrincipal, \WeakReference<object>> $owners */
        $owners = self::$owners ??= new \WeakMap();
        $owners[$principal] = \WeakReference::create($sessions ?? self::$sessionless ??= new \stdClass());
    }

    /** Whether another instance found the caller, so `$sessions` must find its own. */
    public static function foreign(ZitadelPrincipal $principal, ?ZitadelSessions $sessions): bool
    {
        $owner = isset(self::$owners[$principal]) ? self::$owners[$principal]->get() : null;

        return $owner instanceof ZitadelSessions && $owner !== $sessions;
    }

    /**
     * Whether another instance with sessions found the caller. A guard without sessions, such as a
     * token guard of a resource, leaves the caller to every instance.
     */
    public static function elsewhere(ZitadelPrincipal $principal, ZitadelSessions $sessions): bool
    {
        $owner = isset(self::$owners[$principal]) ? self::$owners[$principal]->get() : null;

        return $owner instanceof ZitadelSessions && $owner !== $sessions;
    }

    /** Whether every check of one caller gives the same answer for the other. */
    public static function same(ZitadelPrincipal $one, ZitadelPrincipal $other): bool
    {
        return self::described($one) === self::described($other);
    }

    private static function described(ZitadelPrincipal $principal): string
    {
        $fields = (array) $principal;
        unset($fields['token']);

        return serialize($fields);
    }
}
