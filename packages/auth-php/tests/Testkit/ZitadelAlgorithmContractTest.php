<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Testkit;

use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Jose\ZitadelAlgorithmInterface;
use Zitadel\Auth\Jose\ZitadelPemSigner;
use Zitadel\Auth\Jose\ZitadelSignerInterface;
use Zitadel\Auth\Jose\ZitadelStandardAlgorithms;
use Zitadel\Auth\Testkit\ZitadelAlgorithmContract;

final class ZitadelAlgorithmContractTest extends ZitadelAlgorithmContract
{
    #[\Override]
    protected function createAlgorithm(): ZitadelAlgorithmInterface
    {
        $algorithm = ZitadelStandardAlgorithms::named('ES256');
        self::assertNotNull($algorithm);

        return $algorithm;
    }

    #[\Override]
    protected function createSigner(): ZitadelSignerInterface
    {
        return self::signer();
    }

    private static function signer(): ZitadelPemSigner
    {
        $key = openssl_pkey_new(['private_key_type' => OPENSSL_KEYTYPE_EC, 'curve_name' => 'prime256v1']);
        self::assertNotFalse($key);
        openssl_pkey_export($key, $pem);
        self::assertIsString($pem);

        return new ZitadelPemSigner(new ZitadelSecret($pem), 'ES256');
    }
}
