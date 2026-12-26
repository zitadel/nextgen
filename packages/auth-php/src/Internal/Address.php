<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

/**
 * Checks on host names.
 *
 * @internal
 */
final class Address
{
    public static function isLoopback(string $host): bool
    {
        if ($host === 'localhost') {
            return true;
        }
        $packed = @inet_pton(trim($host, '[]'));
        if ($packed === false) {
            return false;
        }

        return $packed === inet_pton('::1') || (strlen($packed) === 4 && $packed[0] === "\x7f");
    }

    /** True for an address that only the public internet can reach. */
    public static function isPublic(string $ip): bool
    {
        return filter_var($ip, FILTER_VALIDATE_IP, FILTER_FLAG_NO_PRIV_RANGE | FILTER_FLAG_NO_RES_RANGE) !== false
            && !self::isLoopback($ip);
    }
}
