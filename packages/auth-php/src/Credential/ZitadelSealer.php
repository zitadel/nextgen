<?php

declare(strict_types=1);

namespace Zitadel\Auth\Credential;

use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Internal\Base64Url;

/**
 * Encrypts with the configured secrets. The first secret encrypts, and all of them decrypt.
 *
 * The format is equal in all Zitadel auth libraries:
 * `base64url(0x01 || nonce[12] || AES-256-GCM(plain, aad = purpose) || tag[16])` with
 * `key = HKDF-SHA256(secret, no salt, info = "zitadel/v1/" + purpose, 32 bytes)`.
 */
final readonly class ZitadelSealer
{
    private const int MIN_SECRET_LENGTH = 32;
    private const string VERSION = "\x01";

    /**
     * @param list<ZitadelSecret> $secrets
     * @throws ZitadelConfigInvalidException when there is no secret or one is too short
     */
    public function __construct(private array $secrets)
    {
        if ($secrets === []) {
            throw new ZitadelConfigInvalidException('secrets', 'is required');
        }
        foreach ($secrets as $secret) {
            if (strlen($secret->reveal()) < self::MIN_SECRET_LENGTH) {
                throw new ZitadelConfigInvalidException('secrets', 'needs at least 32 bytes each');
            }
        }
    }

    public function seal(string $purpose, #[\SensitiveParameter] string $plain): string
    {
        $secret = $this->secrets[0] ?? throw new ZitadelConfigInvalidException('secrets', 'is required');
        $nonce = random_bytes(12);
        $tag = '';
        $cipher = openssl_encrypt($plain, 'aes-256-gcm', self::key($secret, $purpose), OPENSSL_RAW_DATA, $nonce, $tag, $purpose, 16);
        if ($cipher === false) {
            throw new ZitadelConfigInvalidException('secrets', 'cannot encrypt');
        }

        return Base64Url::encode(self::VERSION . $nonce . $cipher . $tag);
    }

    /**
     * @throws ZitadelTokenInvalidException when the value was not sealed for this purpose by one of the secrets
     */
    public function open(string $purpose, string $value): string
    {
        $raw = Base64Url::decode($value);
        if ($raw !== null && strlen($raw) >= 29 && $raw[0] === self::VERSION) {
            foreach ($this->secrets as $secret) {
                $plain = openssl_decrypt(
                    substr($raw, 13, -16),
                    'aes-256-gcm',
                    self::key($secret, $purpose),
                    OPENSSL_RAW_DATA,
                    substr($raw, 1, 12),
                    substr($raw, -16),
                    $purpose,
                );
                if ($plain !== false) {
                    return $plain;
                }
            }
        }
        throw new ZitadelTokenInvalidException('The value cannot be opened.');
    }

    private static function key(ZitadelSecret $secret, string $purpose): string
    {
        return hash_hkdf('sha256', $secret->reveal(), 32, 'zitadel/v1/' . $purpose);
    }
}
