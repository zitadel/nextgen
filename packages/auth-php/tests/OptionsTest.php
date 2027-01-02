<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests;

use PHPUnit\Framework\Attributes\DataProvider;
use Zitadel\Auth\Dialect\ZitadelV5Dialect;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Identifier\ZitadelKeyId;
use Zitadel\Auth\Jose\ZitadelPemSigner;
use Zitadel\Auth\Logout\ZitadelLogoutReceiverInterface;
use Zitadel\Auth\Proof\ZitadelDPoPSender;
use Zitadel\Auth\ZitadelAuthOptions;

final class OptionsTest extends AuthTestCase
{
    /** @return iterable<string, array{list<string>}> */
    public static function missingReceiverPathsProvider(): iterable
    {
        yield 'refuses an empty receiver path' => [['']];
        yield 'refuses one path twice' => [['own', '/own/']];
        yield 'refuses the root path' => [['/']];
    }

    /** @param list<string> $paths */
    #[DataProvider('missingReceiverPathsProvider')]
    public function testMissingPartsAreRefused(array $paths): void
    {
        $receiver = self::createStub(ZitadelLogoutReceiverInterface::class);
        try {
            $this->auth(new ZitadelAuthOptions(logoutReceivers: array_fill_keys($paths, $receiver)))->routes();
            self::fail('Accepted the receivers.');
        } catch (ZitadelConfigInvalidException $error) {
            self::assertSame('logoutReceivers', $error->field);
        }
    }

    public function testTheDefaultDialectIsNextgen(): void
    {
        self::assertInstanceOf(ZitadelV5Dialect::class, new ZitadelAuthOptions()->dialect);
    }

    public function testBuildsWithAnEs256Key(): void
    {
        $auth = $this->auth(new ZitadelAuthOptions(dpop: DpopKeys::es256()));

        self::assertInstanceOf(ZitadelDPoPSender::class, $auth->serviceTokens()->proofSender());
    }

    /** @return iterable<string, array{ZitadelAuthOptions, string}> */
    public static function refusedDPoPKeysProvider(): iterable
    {
        $good = DpopKeys::es256();
        yield 'refuses an RS256 key' => [new ZitadelAuthOptions(dpop: self::rs256()), 'dpop'];
        yield 'refuses an ES384 key' => [new ZitadelAuthOptions(dpop: DpopKeys::ec('secp384r1', 'ES384')), 'dpop'];
        yield 'refuses two proofs' => [new ZitadelAuthOptions(proofSender: new ZitadelDPoPSender($good), dpop: $good), 'proofSender'];
    }

    #[DataProvider('refusedDPoPKeysProvider')]
    public function testDPoPNeedsAKeyThatItCanUse(ZitadelAuthOptions $options, string $field): void
    {
        try {
            $this->auth($options);
            self::fail('Accepted the DPoP key.');
        } catch (ZitadelConfigInvalidException $error) {
            self::assertSame($field, $error->field);
        }
    }

    private static function rs256(): ZitadelPemSigner
    {
        $key = openssl_pkey_new(['private_key_type' => OPENSSL_KEYTYPE_RSA, 'private_key_bits' => 2048]);
        $pem = '';
        if ($key === false || !openssl_pkey_export($key, $pem) || !is_string($pem)) {
            throw new \RuntimeException('No key could be made.');
        }

        return ZitadelPemSigner::fromPem($pem, 'RS256', new ZitadelKeyId('rsa'));
    }
}
