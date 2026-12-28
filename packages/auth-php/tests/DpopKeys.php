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

    /** The Ed25519 key of the DPoP vectors, made at run time. */
    public static function vector(): ZitadelPemSigner
    {
        return new ZitadelPemSigner(new ZitadelSecret(TestKeys::pem('ed')), 'EdDSA');
    }
}
