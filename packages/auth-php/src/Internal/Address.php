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
    /**
     * The IPv4 ranges that are not the public internet, from the registry of IANA, and the parts of
     * 2000::/3 that are not: protocol assignments with Teredo, documentation and 6to4.
     */
    private const array SPECIAL = [
        ['0.0.0.0', 8],
        ['10.0.0.0', 8],
        ['100.64.0.0', 10],
        ['127.0.0.0', 8],
        ['169.254.0.0', 16],
        ['172.16.0.0', 12],
        ['192.0.0.0', 24],
        ['192.0.2.0', 24],
        ['192.88.99.0', 24],
        ['192.168.0.0', 16],
        ['198.18.0.0', 15],
        ['198.51.100.0', 24],
        ['203.0.113.0', 24],
        ['224.0.0.0', 3],
        ['2001::', 23],
        ['2001:db8::', 32],
        ['2002::', 16],
        ['3fff::', 20],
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
        $packed = filter_var($ip, FILTER_VALIDATE_IP) === false ? false : inet_pton($ip);
        if ($packed === false) {
            return false;
        }
        if (str_starts_with($packed, str_repeat("\0", 10) . "\xff\xff")) {
            $ip = (string) inet_ntop(substr($packed, 12));
        } elseif (strlen($packed) === 16 && !self::isIn($ip, '2000::', 3)) {
            return false;
        }

        return !array_any(self::SPECIAL, static fn(array $range): bool => self::isIn($ip, $range[0], $range[1]));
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
