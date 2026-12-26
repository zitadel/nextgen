<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

/**
 * The few DER forms that OpenSSL needs and PHP cannot build.
 *
 * @internal
 */
final class Der
{
    public static function integer(string $number): string
    {
        $number = ltrim($number, "\0");
        if ($number === '' || ord($number[0]) > 0x7f) {
            $number = "\0" . $number;
        }

        return self::element(0x02, $number);
    }

    public static function sequence(string ...$parts): string
    {
        return self::element(0x30, implode('', $parts));
    }

    /** An RSA public key as PEM; PHP's `openssl_pkey_new` cannot import one without the private part. */
    public static function rsaPublicKey(string $modulus, string $exponent): string
    {
        // The algorithm identifier rsaEncryption with its NULL parameter.
        $algorithm = "\x30\x0d\x06\x09\x2a\x86\x48\x86\xf7\x0d\x01\x01\x01\x05\x00";
        $key = self::sequence(self::integer($modulus), self::integer($exponent));
        $info = self::sequence($algorithm, self::element(0x03, "\0" . $key));

        return "-----BEGIN PUBLIC KEY-----\n" . chunk_split(base64_encode($info), 64, "\n") . "-----END PUBLIC KEY-----\n";
    }

    private static function element(int $tag, string $content): string
    {
        $length = strlen($content);
        if ($length < 128) {
            return chr($tag & 0xff) . chr($length & 0x7f) . $content;
        }
        $bytes = ltrim(pack('N', $length), "\0");

        return chr($tag & 0xff) . chr((0x80 | strlen($bytes)) & 0xff) . $bytes . $content;
    }
}
