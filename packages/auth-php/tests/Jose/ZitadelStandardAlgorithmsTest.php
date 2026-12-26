<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Jose;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Jose\ZitadelPemSigner;
use Zitadel\Auth\Jose\ZitadelPublicKey;
use Zitadel\Auth\Jose\ZitadelStandardAlgorithms;

final class ZitadelStandardAlgorithmsTest extends TestCase
{
    /** @param array<string, mixed> $options */
    #[DataProvider('keys')]
    public function testVerifiesOwnSignatures(string $name, array $options): void
    {
        $key = openssl_pkey_new($options);
        self::assertNotFalse($key);
        openssl_pkey_export($key, $pem);
        self::assertIsString($pem);
        $signer = new ZitadelPemSigner(new ZitadelSecret($pem), $name);
        $signature = $signer->sign('data');
        $algorithm = ZitadelStandardAlgorithms::named($name);

        self::assertNotNull($algorithm);
        self::assertTrue($algorithm->verify($signer->publicKey(), 'data', $signature));
        self::assertFalse($algorithm->verify($signer->publicKey(), 'other', $signature));
        self::assertTrue($algorithm->verify(ZitadelPublicKey::fromJwk($signer->publicKey()->toJwk()), 'data', $signature));
    }

    /** @return iterable<array{string, array<string, mixed>}> */
    public static function keys(): iterable
    {
        yield ['RS256', ['private_key_type' => OPENSSL_KEYTYPE_RSA, 'private_key_bits' => 2048]];
        yield ['ES256', ['private_key_type' => OPENSSL_KEYTYPE_EC, 'curve_name' => 'prime256v1']];
        yield ['ES384', ['private_key_type' => OPENSSL_KEYTYPE_EC, 'curve_name' => 'secp384r1']];
        yield ['ES512', ['private_key_type' => OPENSSL_KEYTYPE_EC, 'curve_name' => 'secp521r1']];
        yield ['EdDSA', ['private_key_type' => OPENSSL_KEYTYPE_ED25519]];
    }

    public function testNeverOffersNoneOrHmac(): void
    {
        self::assertNull(ZitadelStandardAlgorithms::named('none'));
        self::assertNull(ZitadelStandardAlgorithms::named('HS256'));
        self::assertCount(10, ZitadelStandardAlgorithms::all());
    }

    public function testRefusesAKeyOfAnotherAlgorithm(): void
    {
        $signer = new \Zitadel\Auth\Testkit\ZitadelFakeIssuer(new \Nyholm\Psr7\Factory\Psr17Factory(), new \Nyholm\Psr7\Factory\Psr17Factory())->signer;

        self::assertFalse(ZitadelStandardAlgorithms::named('RS256')?->verify($signer->publicKey(), 'd', $signer->sign('d')));
    }
}
