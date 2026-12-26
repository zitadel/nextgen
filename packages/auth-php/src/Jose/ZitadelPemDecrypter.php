<?php

declare(strict_types=1);

namespace Zitadel\Auth\Jose;

use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Internal\Base64Url;
use Zitadel\Auth\Internal\Json;

/**
 * Opens a compact JWE with a private key in PEM form. It accepts RSA-OAEP-256 and ECDH-ES+A256KW
 * with A256GCM only, so RSA1_5 is refused (RFC 8725).
 */
final readonly class ZitadelPemDecrypter implements ZitadelDecrypterInterface
{
    /** The initial value of AES key wrap (RFC 3394). */
    private const string WRAP_IV = "\xA6\xA6\xA6\xA6\xA6\xA6\xA6\xA6";

    /**
     * @throws ZitadelConfigInvalidException when the key is not an RSA or EC private key
     */
    public function __construct(private ZitadelSecret $privateKey)
    {
        $key = openssl_pkey_get_private($privateKey->reveal());
        $details = $key === false ? false : openssl_pkey_get_details($key);
        if (!is_array($details) || !in_array($details['type'] ?? null, [OPENSSL_KEYTYPE_RSA, OPENSSL_KEYTYPE_EC], true)) {
            throw new ZitadelConfigInvalidException('pem', 'is not an RSA or EC private key');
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
        $parts = explode('.', trim($token));
        if (count($parts) !== 5) {
            throw self::refused();
        }
        [$protected] = $parts;
        [$header, $encryptedKey, $iv, $ciphertext, $tag] = array_map(Base64Url::decode(...), $parts);
        $header = $header === null ? null : Json::object($header);
        if (
            $header === null || isset($header['crit']) || isset($header['zip'])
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
        if (!is_array($peer) || ($peer['kty'] ?? null) !== 'EC') {
            throw self::refused();
        }
        /** @var array<string, mixed> $peer */
        $public = openssl_pkey_get_public(ZitadelPublicKey::fromJwk($peer)->pem);
        $shared = $public === false ? false : openssl_pkey_derive($public, $key);
        if ($shared === false) {
            throw self::refused();
        }
        $sized = static fn(string $value): string => pack('N', strlen($value)) . $value;
        $info = static function (string $name) use ($header): string {
            $value = $header[$name] ?? null;

            return is_string($value) ? (Base64Url::decode($value) ?? throw self::refused()) : '';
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
