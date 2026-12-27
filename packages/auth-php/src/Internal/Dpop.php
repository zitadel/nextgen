<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

/**
 * What the sender and the checker of DPoP proofs share (RFC 9449).
 *
 * @internal
 */
final class Dpop
{
    public const string HEADER = 'DPoP';

    public const string NONCE_HEADER = 'DPoP-Nonce';

    public const string TYPE = 'dpop+jwt';

    /** The purpose of the sealed nonce of this server. */
    public const string NONCE_PURPOSE = 'dpop-nonce';

    public const string STANDARD = 'RFC 9449';

    /** The `ath` claim. */
    public static function hash(#[\SensitiveParameter] string $token): string
    {
        return Base64Url::encode(hash('sha256', $token, true));
    }

    /**
     * An address in the form in which two addresses of one resource compare equal (RFC 3986
     * 6.2.2 and 6.2.3): scheme and host in lower case, no default port, "/" for an empty path,
     * and one way to escape each segment, so that an escaped slash stays apart from a slash.
     * Query and fragment go (RFC 9449 4.3).
     *
     * @return string|null null for what is not an absolute address, or names a user
     */
    public static function target(string $address): ?string
    {
        if (
            preg_match('~^([A-Za-z][A-Za-z0-9+.-]*)://([^/?#\s\x00-\x1F\x7F@]+)([^?#\x00-\x1F\x7F]*)(?:[?#][^\x00-\x1F\x7F]*)?$~D', $address, $match) !== 1
            || preg_match('/%(?![0-9A-Fa-f]{2})/', $match[3]) === 1
        ) {
            return null;
        }
        $scheme = strtolower($match[1]);
        $host = strtolower($match[2]);
        $default = ['https' => ':443', 'http' => ':80'][$scheme] ?? null;
        if ($default !== null && str_ends_with($host, $default)) {
            $host = substr($host, 0, -strlen($default));
        }
        // These characters of a segment are written as they are.
        $path = implode('/', array_map(
            static fn(string $segment): string => strtr(rawurlencode(rawurldecode($segment)), [
                '%24' => '$', '%26' => '&', '%2B' => '+', '%3A' => ':', '%3D' => '=', '%40' => '@',
            ]),
            explode('/', $match[3]),
        ));

        return $scheme . '://' . $host . (str_starts_with($path, '/') ? $path : '/' . $path);
    }
}
