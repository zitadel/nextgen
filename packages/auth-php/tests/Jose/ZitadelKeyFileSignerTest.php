<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Jose;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Jose\ZitadelKeyFileSigner;

final class ZitadelKeyFileSignerTest extends TestCase
{
    public function testReadsAServiceAccountKeyFile(): void
    {
        $key = openssl_pkey_new(['private_key_type' => OPENSSL_KEYTYPE_RSA, 'private_key_bits' => 2048]);
        self::assertNotFalse($key);
        openssl_pkey_export($key, $pem);
        $signer = new ZitadelKeyFileSigner(new ZitadelSecret((string) json_encode(['key' => $pem, 'keyId' => 'k', 'userId' => 'u'])));

        self::assertSame('u', $signer->userId->value);
        self::assertSame('k', $signer->publicKey()->keyId?->value);
        self::assertSame(256, strlen($signer->sign('x')));
    }

    public function testRefusesAnotherFile(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelKeyFileSigner(new ZitadelSecret('{}'));
    }

    public function testTakesTheClientOfAnApplicationKey(): void
    {
        $key = openssl_pkey_new(['private_key_bits' => 2048]);
        self::assertNotFalse($key);
        openssl_pkey_export($key, $pem);
        $file = json_encode(['type' => 'application', 'keyId' => 'k', 'key' => $pem, 'clientId' => 'web'], JSON_THROW_ON_ERROR);

        self::assertSame('web', new ZitadelKeyFileSigner(new ZitadelSecret($file))->subject());
    }
}
