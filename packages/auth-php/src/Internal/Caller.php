<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use Zitadel\Auth\Dialect\ZitadelPrincipal;

/**
 * Guards that run one after the other approve one caller.
 *
 * @internal
 */
final class Caller
{
    /** @var \WeakMap<ZitadelPrincipal, true>|null */
    private static ?\WeakMap $approved = null;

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
