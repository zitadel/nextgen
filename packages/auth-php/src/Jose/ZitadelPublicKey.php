<?php

declare(strict_types=1);

namespace Zitadel\Auth\Jose;

use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Identifier\ZitadelKeyId;
use Zitadel\Auth\Internal\Base64Url;
use Zitadel\Auth\Internal\Der;

/**
 * One public key with the algorithm family that it may verify.
 */
final readonly class ZitadelPublicKey
{
    private const array CURVES = ['P-256' => 'prime256v1', 'P-384' => 'secp384r1', 'P-521' => 'secp521r1'];

    /** The length of one coordinate of a point on each curve. */
    private const array COORDINATES = ['P-256' => 32, 'P-384' => 48, 'P-521' => 66];

    /**
     * @param string $pem the key as a PEM `PUBLIC KEY` block
     * @param string|null $algorithm the JWS name that the key is limited to
     */
    public function __construct(
        public string $pem,
        public ?string $algorithm = null,
        public ?ZitadelKeyId $keyId = null,
    ) {}

    /**
     * Reads an RSA, EC or Ed25519 public JWK (RFC 7517, RFC 8037).
     *
     * @param array<string, mixed> $jwk
     * @throws ZitadelTokenInvalidException when the key cannot be used
     */
    public static function fromJwk(array $jwk): self
    {
        $part = static function (string $name) use ($jwk): string {
            $text = $jwk[$name] ?? null;
            $bytes = is_string($text) ? Base64Url::decode($text) : null;

            return $bytes === null || $bytes === ''
                ? throw new ZitadelTokenInvalidException('A public key is incomplete.')
                : $bytes;
        };
        foreach (['d', 'p', 'q', 'dp', 'dq', 'qi', 'oth', 'k'] as $private) {
            if (array_key_exists($private, $jwk)) {
                throw new ZitadelTokenInvalidException('A public key has a private member.');
            }
        }
        $curve = $jwk['crv'] ?? null;
        $coordinate = static function (string $name) use ($part, $curve): string {
            $bytes = $part($name);

            return is_string($curve) && strlen($bytes) === (self::COORDINATES[$curve] ?? null)
                ? $bytes
                : throw new ZitadelTokenInvalidException('A public key is incomplete.');
        };
        $options = match ($jwk['kty'] ?? null) {
            'EC' => is_string($curve) && isset(self::CURVES[$curve])
                ? ['ec' => ['curve_name' => self::CURVES[$curve], 'x' => $coordinate('x'), 'y' => $coordinate('y')]]
                : null,
            'OKP' => $curve === 'Ed25519' ? ['ed25519' => ['pub_key' => $part('x')]] : null,
            default => null,
        };
        if (($jwk['kty'] ?? null) === 'RSA') {
            $exponent = ltrim($part('e'), "\0");
            // Odd, from 3 up to the largest signed 32-bit number.
            $usable = $exponent !== '' && strlen($exponent) <= 4 && (ord($exponent[strlen($exponent) - 1]) & 1) === 1
                && $exponent !== "\x01" && (strlen($exponent) < 4 || ord($exponent[0]) < 128);
            $key = $usable ? openssl_pkey_get_public(Der::rsaPublicKey($part('n'), $exponent)) : false;
        } else {
            $key = $options === null ? false : @openssl_pkey_new($options);
        }
        $details = $key === false ? false : openssl_pkey_get_details($key);
        $pem = is_array($details) ? ($details['key'] ?? null) : null;
        if (!is_string($pem)) {
            throw new ZitadelTokenInvalidException('A public key cannot be read.');
        }
        $algorithm = $jwk['alg'] ?? null;
        $keyId = $jwk['kid'] ?? null;

        return new self(
            $pem,
            is_string($algorithm) ? $algorithm : null,
            is_string($keyId) && $keyId !== '' ? new ZitadelKeyId($keyId) : null,
        );
    }

    /**
     * The key as a public JWK, without `alg` and `kid` when they are unknown.
     *
     * @return array<string, string>
     */
    public function toJwk(): array
    {
        $key = openssl_pkey_get_public($this->pem);
        $details = $key === false ? false : openssl_pkey_get_details($key);
        if (!is_array($details)) {
            throw new ZitadelTokenInvalidException('A public key cannot be read.');
        }
        $encode = static fn(mixed $bytes): string => is_string($bytes) ? Base64Url::encode($bytes) : '';
        $rsa = $details['rsa'] ?? null;
        $ec = $details['ec'] ?? null;
        $ed = $details['ed25519'] ?? null;
        $jwk = match (true) {
            is_array($rsa) => ['kty' => 'RSA', 'n' => $encode($rsa['n'] ?? null), 'e' => $encode($rsa['e'] ?? null)],
            is_array($ec) => [
                'kty' => 'EC',
                'crv' => (string) array_search($ec['curve_name'] ?? null, self::CURVES, true),
                'x' => $encode(str_pad(self::text($ec['x'] ?? null), self::size($details), "\0", STR_PAD_LEFT)),
                'y' => $encode(str_pad(self::text($ec['y'] ?? null), self::size($details), "\0", STR_PAD_LEFT)),
            ],
            is_array($ed) => ['kty' => 'OKP', 'crv' => 'Ed25519', 'x' => $encode($ed['pub_key'] ?? null)],
            default => throw new ZitadelTokenInvalidException('A public key has an unsupported type.'),
        };
        if ($this->algorithm !== null) {
            $jwk['alg'] = $this->algorithm;
        }
        if ($this->keyId !== null) {
            $jwk['kid'] = $this->keyId->value;
        }

        return $jwk;
    }

    private static function text(mixed $value): string
    {
        return is_string($value) ? $value : '';
    }

    /** @param array<array-key, mixed> $details */
    private static function size(array $details): int
    {
        $bits = $details['bits'] ?? 0;

        return is_int($bits) ? intdiv($bits + 7, 8) : 0;
    }
}
