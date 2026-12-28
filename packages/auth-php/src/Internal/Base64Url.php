<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

/**
 * Base64 with the URL alphabet and no padding (RFC 4648 section 5).
 *
 * @internal
 */
final class Base64Url
{
    public static function encode(#[\SensitiveParameter] string $bytes): string
    {
        return rtrim(strtr(base64_encode($bytes), '+/', '-_'), '=');
    }

    /**
     * Null when the text is not canonical base64url: no padding, no white space and no unused
     * bits, so that one value has one text.
     */
    public static function decode(#[\SensitiveParameter] string $text): ?string
    {
        if (preg_match('/^[A-Za-z0-9_-]*$/D', $text) !== 1 || strlen($text) % 4 === 1) {
            return null;
        }
        $bytes = base64_decode(strtr($text, '-_', '+/'), true);

        return $bytes === false || self::encode($bytes) !== $text ? null : $bytes;
    }
}
