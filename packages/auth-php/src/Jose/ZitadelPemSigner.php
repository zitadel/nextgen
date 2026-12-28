<?php

declare(strict_types=1);

namespace Zitadel\Auth\Jose;

use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Identifier\ZitadelKeyId;

/**
 * Signs with a private key in PEM form, with RS256, ES256, ES384 or EdDSA.
 *
 * PS signing is refused, because PHP cannot set the salt length that RFC 7518 requires.
 */
final readonly class ZitadelPemSigner implements ZitadelSignerInterface
{
    private const array ALGORITHMS = [
        'RS256' => [OPENSSL_KEYTYPE_RSA, OPENSSL_ALGO_SHA256, 0],
        'ES256' => [OPENSSL_KEYTYPE_EC, OPENSSL_ALGO_SHA256, 32],
        'ES384' => [OPENSSL_KEYTYPE_EC, OPENSSL_ALGO_SHA384, 48],
        'EdDSA' => [OPENSSL_KEYTYPE_ED25519, 0, 0],
    ];

    private ZitadelPublicKey $publicKey;

    /**
     * @throws ZitadelConfigInvalidException when the key does not fit the algorithm
     */
    public function __construct(
        private ZitadelSecret $privateKey,
        private string $algorithm = 'RS256',
        ?ZitadelKeyId $keyId = null,
    ) {
        $text = $privateKey->reveal();
        // A SEC 1 key is refused, as in each Zitadel library.
        $key = str_contains($text, 'BEGIN EC PRIVATE KEY') ? false : openssl_pkey_get_private($text);
        $details = $key === false ? false : openssl_pkey_get_details($key);
        $pem = is_array($details) ? ($details['key'] ?? null) : null;
        if (
            !is_array($details) || !is_string($pem) || !isset(self::ALGORITHMS[$algorithm])
            || ($details['type'] ?? null) !== self::ALGORITHMS[$algorithm][0]
            || !self::fits($details, self::ALGORITHMS[$algorithm])
        ) {
            throw new ZitadelConfigInvalidException('privateKey', 'is not a private key for the algorithm');
        }
        $this->publicKey = new ZitadelPublicKey($pem, $algorithm, $keyId);
    }

    /**
     * An RSA key of at least 2048 bits, or an EC key on the curve of the algorithm.
     *
     * @param array<array-key, mixed> $details
     * @param array{int, int, int} $algorithm
     */
    private static function fits(array $details, array $algorithm): bool
    {
        $bits = $details['bits'] ?? 0;

        return match ($algorithm[0]) {
            OPENSSL_KEYTYPE_RSA => $bits >= 2048,
            OPENSSL_KEYTYPE_EC => is_int($bits) && intdiv($bits + 7, 8) === $algorithm[2],
            default => true,
        };
    }

    public static function fromPem(#[\SensitiveParameter] string $pem, string $algorithm, ZitadelKeyId $keyId): self
    {
        return new self(new ZitadelSecret($pem), $algorithm, $keyId);
    }

    public static function fromFile(string $path, string $algorithm, ZitadelKeyId $keyId): self
    {
        $pem = is_file($path) ? file_get_contents($path) : false;
        if ($pem === false || $pem === '') {
            throw new ZitadelConfigInvalidException('privateKey', 'cannot be read from the file');
        }

        return self::fromPem($pem, $algorithm, $keyId);
    }

    #[\Override]
    public function sign(string $data): string
    {
        [$type, $digest, $size] = self::ALGORITHMS[$this->algorithm];
        $key = openssl_pkey_get_private($this->privateKey->reveal());
        $signature = '';
        if ($key === false || !openssl_sign($data, $signature, $key, $digest, 0) || !is_string($signature)) {
            throw new ZitadelConfigInvalidException('privateKey', 'cannot sign');
        }

        return $type === OPENSSL_KEYTYPE_EC ? self::toRaw($signature, $size) : $signature;
    }

    #[\Override]
    public function publicKey(): ZitadelPublicKey
    {
        return $this->publicKey;
    }

    /** Turns the DER form of OpenSSL into the raw `r || s` form of JWS. */
    private static function toRaw(string $der, int $size): string
    {
        $offset = ord($der[1]) === 0x81 ? 3 : 2;
        $raw = '';
        for ($i = 0; $i < 2; $i++) {
            $length = ord($der[$offset + 1]);
            $raw .= str_pad(ltrim(substr($der, $offset + 2, $length), "\0"), $size, "\0", STR_PAD_LEFT);
            $offset += 2 + $length;
        }

        return $raw;
    }
}
