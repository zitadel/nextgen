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
    /** @var \WeakMap<ZitadelPrincipal, true>|null */
    private static ?\WeakMap $approved = null;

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

    /** Whether the instance of `$sessions` is not the one that found the caller. */
    public static function elsewhere(ZitadelPrincipal $principal, ZitadelSessions $sessions): bool
    {
        $owner = isset(self::$owners[$principal]) ? self::$owners[$principal]->get() : null;

        return $owner !== null && $owner !== $sessions;
    }

    public static function approve(ZitadelPrincipal $principal): void
    {
        /** @var \WeakMap<ZitadelPrincipal, true> $approved */
        $approved = self::$approved ??= new \WeakMap();
        $approved[$principal] = true;
    }

    /** True for a caller that a guard passed, not for one that only a middleware found. */
    public static function approved(ZitadelPrincipal $principal): bool
    {
        return isset(self::$approved[$principal]);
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
