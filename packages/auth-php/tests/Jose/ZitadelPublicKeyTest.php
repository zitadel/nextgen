<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Jose;

use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Jose\ZitadelPublicKey;
use Zitadel\Auth\Tests\AuthTestCase;

final class ZitadelPublicKeyTest extends AuthTestCase
{
    public function testRoundTripsAnEcKey(): void
    {
        $key = $this->issuer->signer->publicKey();
        $read = ZitadelPublicKey::fromJwk($key->toJwk());

        self::assertSame($key->pem, $read->pem);
        self::assertSame('ES256', $read->algorithm);
        self::assertSame('fake-1', $read->keyId?->value);
    }

    public function testRefusesASymmetricKey(): void
    {
        $this->expectException(ZitadelTokenInvalidException::class);

        ZitadelPublicKey::fromJwk(['kty' => 'oct', 'k' => 'c2VjcmV0']);
    }
}
