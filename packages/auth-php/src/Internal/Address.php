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
    /** Ranges that the filter of PHP lets through, but that do not lead to a public server. */
    private const array SPECIAL = [
        ['100.64.0.0', 10],
        ['192.0.0.0', 24],
        ['198.18.0.0', 15],
        ['224.0.0.0', 4],
        ['240.0.0.0', 4],
        ['::', 96],
        ['64:ff9b::', 96],
        ['64:ff9b:1::', 48],
        ['2001::', 32],
        ['2002::', 16],
        ['ff00::', 8],
    ];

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
            && !self::isLoopback($ip)
            && !array_any(self::SPECIAL, static fn(array $range): bool => self::isIn($ip, $range[0], $range[1]));
    }

    private static function isIn(string $ip, string $network, int $bits): bool
    {
        $address = (string) inet_pton($ip);
        $start = (string) inet_pton($network);
        if (strlen($address) !== strlen($start)) {
            return false;
        }
        $bytes = intdiv($bits, 8);
        if (strncmp($address, $start, $bytes) !== 0) {
            return false;
        }
        $rest = $bits % 8;

        return $rest === 0 || (ord($address[$bytes]) >> (8 - $rest)) === (ord($start[$bytes]) >> (8 - $rest));
    }
}
