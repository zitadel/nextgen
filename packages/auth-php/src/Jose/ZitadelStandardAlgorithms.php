<?php

declare(strict_types=1);

namespace Zitadel\Auth\Jose;

use Zitadel\Auth\Internal\Der;

/**
 * The algorithms RS, PS, ES (256, 384, 512) and EdDSA. `none` and the HMAC names are never here.
 */
final readonly class ZitadelStandardAlgorithms implements ZitadelAlgorithmInterface
{
    private const array ALGORITHMS = [
        'RS256' => [OPENSSL_KEYTYPE_RSA, OPENSSL_ALGO_SHA256, 0],
        'RS384' => [OPENSSL_KEYTYPE_RSA, OPENSSL_ALGO_SHA384, 0],
        'RS512' => [OPENSSL_KEYTYPE_RSA, OPENSSL_ALGO_SHA512, 0],
        'PS256' => [OPENSSL_KEYTYPE_RSA, OPENSSL_ALGO_SHA256, OPENSSL_PKCS1_PSS_PADDING],
        'PS384' => [OPENSSL_KEYTYPE_RSA, OPENSSL_ALGO_SHA384, OPENSSL_PKCS1_PSS_PADDING],
        'PS512' => [OPENSSL_KEYTYPE_RSA, OPENSSL_ALGO_SHA512, OPENSSL_PKCS1_PSS_PADDING],
        'ES256' => [OPENSSL_KEYTYPE_EC, OPENSSL_ALGO_SHA256, 32],
        'ES384' => [OPENSSL_KEYTYPE_EC, OPENSSL_ALGO_SHA384, 48],
        'ES512' => [OPENSSL_KEYTYPE_EC, OPENSSL_ALGO_SHA512, 66],
        'EdDSA' => [OPENSSL_KEYTYPE_ED25519, 0, 0],
    ];

    private function __construct(private string $name) {}

    public static function named(string $name): ?self
    {
        return isset(self::ALGORITHMS[$name]) ? new self($name) : null;
    }

    /** @return list<self> */
    public static function all(): array
    {
        return array_map(static fn(string $name): self => new self($name), array_keys(self::ALGORITHMS));
    }

    #[\Override]
    public function name(): string
    {
        return $this->name;
    }

    #[\Override]
    public function verify(ZitadelPublicKey $key, string $data, string $signature): bool
    {
        [$type, $digest, $extra] = self::ALGORITHMS[$this->name];
        $public = openssl_pkey_get_public($key->pem);
        $details = $public === false ? false : openssl_pkey_get_details($public);
        if (
            $public === false || !is_array($details) || ($details['type'] ?? null) !== $type
            || ($key->algorithm !== null && $key->algorithm !== $this->name)
        ) {
            return false;
        }
        $bits = $details['bits'] ?? 0;
        if ($type === OPENSSL_KEYTYPE_RSA && (!is_int($bits) || $bits < 2048)) {
            return false;
        }
        if ($type === OPENSSL_KEYTYPE_EC) {
            if (strlen($signature) !== 2 * $extra || !is_int($bits) || intdiv($bits + 7, 8) !== $extra) {
                return false;
            }
            $signature = self::toDer($signature);
        }
        $padding = $type === OPENSSL_KEYTYPE_RSA ? $extra : 0;

        return openssl_verify($data, $signature, $public, $digest, $padding) === 1;
    }

    /** Turns the raw `r || s` form into the DER form that OpenSSL reads. */
    private static function toDer(string $raw): string
    {
        $half = max(1, intdiv(strlen($raw), 2));

        return Der::sequence(Der::integer(substr($raw, 0, $half)), Der::integer(substr($raw, $half)));
    }
}
