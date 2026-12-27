<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Tests;

use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Jose\ZitadelPemSigner;

/**
 * A key for the DPoP tests.
 */
final class DpopKeys
{
    public static function es256(): ZitadelPemSigner
    {
        $key = openssl_pkey_new(['private_key_type' => OPENSSL_KEYTYPE_EC, 'curve_name' => 'prime256v1']);
        $pem = '';
        if ($key === false || !openssl_pkey_export($key, $pem) || !is_string($pem)) {
            throw new \RuntimeException('No key could be made.');
        }

        return new ZitadelPemSigner(new ZitadelSecret($pem), 'ES256');
    }
}
