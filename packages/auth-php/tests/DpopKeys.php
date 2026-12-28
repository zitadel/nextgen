<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests;

use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Jose\ZitadelPemSigner;

/**
 * Keys for the DPoP tests.
 */
final class DpopKeys
{
    private const array PRIVATE_KEY = [
        'kty' => 'OKP',
        'crv' => 'Ed25519',
        'x' => 'nQF4gn3WDwj3sD8g_skDn2XHxEB7ZWSilu2iDFBFuY4',
        'd' => 'QjMgbjxheUpropI_Az3s3PypU1P9Wwr8V8FjaGrC0EI',
    ];

    public static function es256(): ZitadelPemSigner
    {
        return self::ec('prime256v1', 'ES256');
    }

    public static function ec(string $curve, string $algorithm): ZitadelPemSigner
    {
        $key = openssl_pkey_new(['private_key_type' => OPENSSL_KEYTYPE_EC, 'curve_name' => $curve]);
        $pem = '';
        if ($key === false || !openssl_pkey_export($key, $pem) || !is_string($pem)) {
            throw new \RuntimeException('No key could be made.');
        }

        return new ZitadelPemSigner(new ZitadelSecret($pem), $algorithm);
    }

    /** The Ed25519 key of the DPoP vectors, as PKCS #8. */
    public static function vector(): ZitadelPemSigner
    {
        $seed = base64_decode(strtr(self::PRIVATE_KEY['d'], '-_', '+/'), true);
        $der = hex2bin('302e020100300506032b657004220420') . $seed;

        return new ZitadelPemSigner(
            new ZitadelSecret("-----BEGIN PRIVATE KEY-----\n" . chunk_split(base64_encode($der), 64, "\n") . "-----END PRIVATE KEY-----\n"),
            'EdDSA',
        );
    }
}
