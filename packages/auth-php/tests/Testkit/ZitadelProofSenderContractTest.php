<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Testkit;

use Nyholm\Psr7\Request;
use Psr\Http\Message\RequestInterface;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Jose\ZitadelPemSigner;
use Zitadel\Auth\Proof\ZitadelHttpSignatureSender;
use Zitadel\Auth\Proof\ZitadelProofSenderInterface;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Testkit\ZitadelProofSenderContract;

final class ZitadelProofSenderContractTest extends ZitadelProofSenderContract
{
    #[\Override]
    protected function createSender(): ZitadelProofSenderInterface
    {
        return new ZitadelHttpSignatureSender(self::signer(), 'agent', new ZitadelFixedClock());
    }

    #[\Override]
    protected function createRequest(): RequestInterface
    {
        return new Request('GET', 'https://api.test/a');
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
