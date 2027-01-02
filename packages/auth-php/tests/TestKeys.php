<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests;

use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Jose\ZitadelPemSigner;

/**
 * Keys made at run time, and the tokens signed or encrypted with them.
 *
 * A name such as `rsa-1` always gives the same key within one process.
 */
final class TestKeys
{
    private const array RSA = ['private_key_type' => OPENSSL_KEYTYPE_RSA, 'private_key_bits' => 2048];
    private const array EC = ['private_key_type' => OPENSSL_KEYTYPE_EC, 'curve_name' => 'prime256v1'];
    private const array ED = ['private_key_type' => OPENSSL_KEYTYPE_ED25519];

    /** @var array<string, string> */
    private static array $pems = [];

    public static function pem(string $name): string
    {
        return self::$pems[$name] ??= self::fresh(match (true) {
            $name === 'weak' => ['private_key_type' => OPENSSL_KEYTYPE_RSA, 'private_key_bits' => 1024],
            str_starts_with($name, 'rsa') || str_starts_with($name, 'other-rsa') => self::RSA,
            str_starts_with($name, 'ec') || str_starts_with($name, 'other-ec') => self::EC,
            default => self::ED,
        });
    }

    /** @return array<string, string> the public members of the JWK */
    public static function jwk(string $name): array
    {
        $details = self::details($name);
        if (isset($details['rsa'])) {
            return ['kty' => 'RSA', 'n' => self::member($details['rsa'], 'n'), 'e' => self::member($details['rsa'], 'e')];
        }
        if (isset($details['ec'])) {
            return ['kty' => 'EC', 'crv' => 'P-256', 'x' => self::member($details['ec'], 'x', 32), 'y' => self::member($details['ec'], 'y', 32)];
        }

        return ['kty' => 'OKP', 'crv' => 'Ed25519', 'x' => self::member($details['ed25519'] ?? null, 'pub_key')];
    }

    /** The private member `d` of the JWK of an EC or Ed25519 key. */
    public static function privateMember(string $name): string
    {
        $details = self::details($name);

        return isset($details['ec'])
            ? self::member($details['ec'], 'd', 32)
            : self::member($details['ed25519'] ?? null, 'priv_key');
    }

    /** The RFC 7638 thumbprint of an EC or Ed25519 key. */
    public static function thumbprint(string $name): string
    {
        $jwk = self::jwk($name);
        ksort($jwk);

        return self::encode(hash('sha256', json_encode($jwk, JSON_THROW_ON_ERROR | JSON_UNESCAPED_SLASHES), true));
    }

    /** @return array<string, string> the members of a public key on P-384 */
    public static function p384(): array
    {
        $key = openssl_pkey_new(['private_key_type' => OPENSSL_KEYTYPE_EC, 'curve_name' => 'secp384r1']);
        $details = $key === false ? false : openssl_pkey_get_details($key);
        $point = $details === false ? null : ($details['ec'] ?? null);

        return ['crv' => 'P-384', 'x' => self::member($point, 'x'), 'y' => self::member($point, 'y')];
    }

    /** A line break inside the ciphertext of a compact JWE. */
    public static function splitCiphertext(string $token): string
    {
        $parts = explode('.', $token);
        $parts[3] = substr($parts[3], 0, 2) . "\n" . substr($parts[3], 2);

        return implode('.', $parts);
    }

    /**
     * A compact JWS over exactly these bytes. `{jwk:name}` and `{private:name}` in the header
     * stand for the public JWK and the private member of that key.
     */
    public static function jws(string $key, string $header, string $claims): string
    {
        $input = self::input($header, $claims);

        return $input . '.' . self::encode(self::signature($key, $input));
    }

    /** A JWS with an HMAC of the given secret. */
    public static function hmac(string $secret, string $header, string $claims): string
    {
        $input = self::input($header, $claims);

        return $input . '.' . self::encode(hash_hmac('sha256', $input, $secret, true));
    }

    /** A JWS with an empty signature. */
    public static function unsigned(string $header, string $claims): string
    {
        return self::input($header, $claims) . '.';
    }

    /** The token with other claims than the signature covers. */
    public static function reclaimed(string $token, string $claims): string
    {
        $parts = explode('.', $token);
        $parts[1] = self::encode($claims);

        return implode('.', $parts);
    }

    /** A line break before the last four characters. */
    public static function broken(string $token): string
    {
        return substr($token, 0, -4) . "\n" . substr($token, -4);
    }

    /** The last character with one of its unused bits set. */
    public static function unusedBits(string $token): string
    {
        return substr($token, 0, -1) . chr((ord(substr($token, -1)[0]) + 1) % 256);
    }

    /**
     * A compact JWE to the key `$key`. `{epk}` in the header stands for a new ephemeral key.
     *
     * The options are: `pkcs1` for RSA1_5, `direct` for ECDH-ES without key wrap, `cek` and `iv`
     * for other lengths, `apu` and `apv` for the party information of the key derivation, and
     * `epk` for members that replace those of the ephemeral key.
     *
     * @param array{pkcs1?: bool, direct?: bool, cek?: int, iv?: int, apu?: string, apv?: string, epk?: array<string, mixed>} $options
     */
    public static function jwe(string $key, string $header, string $plaintext = 'hello', array $options = []): string
    {
        $recipient = self::details($key);
        $public = openssl_pkey_get_public(self::string($recipient, 'key'));
        if ($public === false) {
            throw new \RuntimeException('The key cannot be read.');
        }
        $length = $options['cek'] ?? 32;
        $content = random_bytes(max(1, $length));
        $wrapped = '';
        $ephemeral = openssl_pkey_new(self::EC);
        if ($ephemeral === false) {
            throw new \RuntimeException('No key could be made.');
        }
        $details = openssl_pkey_get_details($ephemeral);
        $point = $details === false ? null : ($details['ec'] ?? null);
        $epk = [
            'kty' => 'EC',
            'crv' => 'P-256',
            'x' => self::member($point, 'x', 32),
            'y' => self::member($point, 'y', 32),
            ...($options['epk'] ?? []),
        ];
        $header = str_replace('{epk}', json_encode($epk, JSON_THROW_ON_ERROR), $header);
        if (isset($recipient['ec'])) {
            $shared = openssl_pkey_derive($public, $ephemeral);
            if ($shared === false) {
                throw new \RuntimeException('No secret could be agreed.');
            }
            $direct = $options['direct'] ?? false;
            $sized = static fn(string $value): string => pack('N', strlen($value)) . $value;
            $agreed = hash(
                'sha256',
                pack('N', 1) . $shared . $sized($direct ? 'A256GCM' : 'ECDH-ES+A256KW')
                    . $sized($options['apu'] ?? '') . $sized($options['apv'] ?? '') . pack('N', 256),
                true,
            );
            if ($direct) {
                $content = $agreed;
            } else {
                $wrapped = (string) openssl_encrypt($content, 'id-aes256-wrap', $agreed, OPENSSL_RAW_DATA, str_repeat("\xA6", 8));
            }
        } elseif ($options['pkcs1'] ?? false) {
            openssl_public_encrypt($content, $wrapped, $public, OPENSSL_PKCS1_PADDING);
        } else {
            openssl_public_encrypt($content, $wrapped, $public, OPENSSL_PKCS1_OAEP_PADDING, 'sha256');
        }
        $protected = self::encode($header);
        $iv = random_bytes(max(1, $options['iv'] ?? 12));
        $tag = '';
        $cipher = strlen($content) === 16 ? 'aes-128-gcm' : 'aes-256-gcm';
        $sealed = openssl_encrypt($plaintext, $cipher, $content, OPENSSL_RAW_DATA, $iv, $tag, $protected);
        if ($sealed === false) {
            throw new \RuntimeException('Nothing could be encrypted.');
        }

        return implode('.', [$protected, self::encode(is_string($wrapped) ? $wrapped : ''), self::encode($iv), self::encode($sealed), self::encode($tag)]);
    }

    public static function encode(string $bytes): string
    {
        return rtrim(strtr(base64_encode($bytes), '+/', '-_'), '=');
    }

    /** Changes the first byte of one part of a compact token. */
    public static function changed(string $token, int $part): string
    {
        $parts = explode('.', $token);
        $first = $parts[$part][0] === 'A' ? 'B' : 'A';
        $parts[$part] = $first . substr($parts[$part], 1);

        return implode('.', $parts);
    }

    private static function input(string $header, string $claims): string
    {
        $header = (string) preg_replace_callback(
            '/\{(jwk|private):([a-z0-9-]+)\}/',
            static fn(array $found): string => $found[1] === 'jwk'
                ? json_encode(self::jwk($found[2]), JSON_THROW_ON_ERROR)
                : self::privateMember($found[2]),
            $header,
        );

        return self::encode($header) . '.' . self::encode($claims);
    }

    private static function signature(string $key, string $input): string
    {
        if ($key === 'rsa-pss') {
            $signature = '';
            openssl_sign($input, $signature, self::pem($key), OPENSSL_ALGO_SHA256, OPENSSL_PKCS1_PSS_PADDING);

            return is_string($signature) ? $signature : '';
        }
        $details = self::details($key);
        $algorithm = isset($details['rsa']) ? 'RS256' : (isset($details['ec']) ? 'ES256' : 'EdDSA');

        return new ZitadelPemSigner(new ZitadelSecret(self::pem($key)), $algorithm)->sign($input);
    }

    /** @return array<array-key, mixed> */
    private static function details(string $name): array
    {
        $key = openssl_pkey_get_private(self::pem($name));
        $details = $key === false ? false : openssl_pkey_get_details($key);
        if ($details === false) {
            throw new \RuntimeException('The key cannot be read.');
        }

        return $details;
    }

    /** @param array<string, mixed> $options */
    private static function fresh(array $options): string
    {
        $key = openssl_pkey_new($options);
        $pem = '';
        if ($key === false || !openssl_pkey_export($key, $pem) || !is_string($pem)) {
            throw new \RuntimeException('No key could be made.');
        }

        return $pem;
    }

    /** One binary member of the details of a key, in base64url, padded to the size. */
    private static function member(mixed $details, string $name, int $size = 0): string
    {
        return self::encode(str_pad(self::string($details, $name), $size, "\0", STR_PAD_LEFT));
    }

    private static function string(mixed $details, string $name): string
    {
        $value = is_array($details) ? ($details[$name] ?? null) : null;
        if (!is_string($value)) {
            throw new \RuntimeException('The key has no ' . $name . '.');
        }

        return $value;
    }
}
