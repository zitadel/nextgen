<?php

declare(strict_types=1);

namespace Zitadel\Auth\Jose;

use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Internal\Base64Url;
use Zitadel\Auth\Internal\Json;

/**
 * Opens a compact JWE with a private key in PEM form: RSA of at least 2048 bits, or EC on P-256.
 * It accepts RSA-OAEP-256 and ECDH-ES+A256KW with A256GCM only, so RSA1_5 is refused (RFC 8725).
 * The steps are the same in each Zitadel library.
 */
final readonly class ZitadelPemDecrypter implements ZitadelDecrypterInterface
{
    /** The initial value of AES key wrap (RFC 3394). */
    private const string WRAP_IV = "\xA6\xA6\xA6\xA6\xA6\xA6\xA6\xA6";

    /**
     * @throws ZitadelConfigInvalidException when the key is not an RSA or P-256 private key
     */
    public function __construct(private ZitadelSecret $privateKey)
    {
        $text = $privateKey->reveal();
        // A SEC 1 key is refused, as in each Zitadel library.
        $key = str_contains($text, 'BEGIN EC PRIVATE KEY') ? false : openssl_pkey_get_private($text);
        $details = $key === false ? false : openssl_pkey_get_details($key);
        $usable = is_array($details) && match ($details['type'] ?? null) {
            OPENSSL_KEYTYPE_RSA => ($details['bits'] ?? 0) >= 2048,
            OPENSSL_KEYTYPE_EC => is_array($details['ec'] ?? null) && ($details['ec']['curve_name'] ?? null) === 'prime256v1',
            default => false,
        };
        if (!$usable) {
            throw new ZitadelConfigInvalidException('pem', 'is not an RSA or P-256 private key');
        }
    }

    public static function fromPem(#[\SensitiveParameter] string $pem): self
    {
        return new self(new ZitadelSecret($pem));
    }

    public static function fromFile(string $path): self
    {
        $pem = is_file($path) ? file_get_contents($path) : false;
        if ($pem === false || $pem === '') {
            throw new ZitadelConfigInvalidException('pem', 'cannot be read from the file');
        }

        return self::fromPem($pem);
    }

    #[\Override]
    public function decrypt(#[\SensitiveParameter] string $token): string
    {
        $parts = explode('.', trim($token, " \t\r\n"));
        if (count($parts) !== 5) {
            throw self::refused();
        }
        [$protected] = $parts;
        [$header, $encryptedKey, $iv, $ciphertext, $tag] = array_map(Base64Url::decode(...), $parts);
        $header = $header === null ? null : Json::object($header);
        if (
            $header === null || array_key_exists('crit', $header) || array_key_exists('zip', $header)
            || ($header['enc'] ?? null) !== 'A256GCM'
            || $encryptedKey === null || $ciphertext === null
            || $iv === null || strlen($iv) !== 12 || $tag === null || strlen($tag) !== 16
        ) {
            throw self::refused();
        }
        $key = openssl_pkey_get_private($this->privateKey->reveal());
        if ($key === false) {
            throw self::refused();
        }
        $content = match ($header['alg'] ?? null) {
            'RSA-OAEP-256' => self::rsa($key, $encryptedKey),
            'ECDH-ES+A256KW' => self::agreed($key, $header, $encryptedKey),
            default => throw self::refused(),
        };
        if (strlen($content) !== 32) {
            throw self::refused();
        }
        $plain = openssl_decrypt($ciphertext, 'aes-256-gcm', $content, OPENSSL_RAW_DATA, $iv, $tag, $protected);

        return $plain === false ? throw self::refused() : $plain;
    }

    private static function rsa(\OpenSSLAsymmetricKey $key, string $encryptedKey): string
    {
        $content = '';
        $opened = openssl_private_decrypt($encryptedKey, $content, $key, OPENSSL_PKCS1_OAEP_PADDING, 'sha256');

        return $opened && is_string($content) ? $content : throw self::refused();
    }

    /**
     * The content key of ECDH-ES with AES key wrap (RFC 7518, section 4.6).
     *
     * @param array<string, mixed> $header
     */
    private static function agreed(\OpenSSLAsymmetricKey $key, array $header, string $encryptedKey): string
    {
        $peer = $header['epk'] ?? null;
        $size = static fn(mixed $value): int => is_string($value) ? strlen(Base64Url::decode($value) ?? '') : 0;
        if (
            !is_array($peer) || ($peer['kty'] ?? null) !== 'EC' || ($peer['crv'] ?? null) !== 'P-256' || array_key_exists('d', $peer)
            || $size($peer['x'] ?? null) !== 32 || $size($peer['y'] ?? null) !== 32 || strlen($encryptedKey) !== 40
        ) {
            throw self::refused();
        }
        /** @var array<string, mixed> $peer */
        try {
            $public = openssl_pkey_get_public(ZitadelPublicKey::fromJwk($peer)->pem);
        } catch (ZitadelConfigInvalidException) {
            throw self::refused();
        }
        $shared = $public === false ? false : openssl_pkey_derive($public, $key);
        if ($shared === false) {
            throw self::refused();
        }
        $sized = static fn(string $value): string => pack('N', strlen($value)) . $value;
        $info = static function (string $name) use ($header): string {
            if (!array_key_exists($name, $header)) {
                return '';
            }
            $value = $header[$name];

            return is_string($value) ? (Base64Url::decode($value) ?? throw self::refused()) : throw self::refused();
        };
        // Concat KDF with one round, which gives the 256 bits of the wrapping key.
        $wrapping = hash(
            'sha256',
            pack('N', 1) . $shared . $sized('ECDH-ES+A256KW') . $sized($info('apu')) . $sized($info('apv')) . pack('N', 256),
            true,
        );
        $content = openssl_decrypt($encryptedKey, 'id-aes256-wrap', $wrapping, OPENSSL_RAW_DATA, self::WRAP_IV);

        return $content === false ? throw self::refused() : $content;
    }

    private static function refused(): ZitadelTokenInvalidException
    {
        return new ZitadelTokenInvalidException('The encrypted token cannot be opened.');
    }
}
