<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\Attributes\TestWith;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Identifier\ZitadelKeyId;
use Zitadel\Auth\Jose\ZitadelPemSigner;
use Zitadel\Auth\Logout\ZitadelLogoutReceiverInterface;
use Zitadel\Auth\Proof\ZitadelDPoPSender;
use Zitadel\Auth\ZitadelAuthOptions;

final class OptionsTest extends AuthTestCase
{
    /** @param list<string> $paths */
    #[TestWith([['own', '/own/']], 'one path twice')]
    #[TestWith([['']], 'refuses a receiver path that no request can match')]
    #[TestWith([['/']], 'the root path')]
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

    public function testBuildsWithAnEs256Key(): void
    {
        $auth = $this->auth(new ZitadelAuthOptions(dpop: DpopKeys::es256()));

        self::assertInstanceOf(ZitadelDPoPSender::class, $auth->serviceTokens()->proofSender());
    }

    /** @return iterable<string, array{ZitadelAuthOptions}> */
    public static function refusedDPoPKeys(): iterable
    {
        $good = DpopKeys::es256();
        yield 'refuses an RS256 key' => [new ZitadelAuthOptions(dpop: self::rs256())];
        yield 'refuses two proofs' => [new ZitadelAuthOptions(proofSender: new ZitadelDPoPSender($good), dpop: $good)];
        yield 'refuses an ES384 key' => [new ZitadelAuthOptions(dpop: DpopKeys::ec('secp384r1', 'ES384'))];
    }

    #[DataProvider('refusedDPoPKeys')]
    public function testDPoPNeedsAKeyThatItCanUse(ZitadelAuthOptions $options): void
    {
        try {
            $this->auth($options);
            self::fail('Accepted the DPoP key.');
        } catch (ZitadelConfigInvalidException) {
            $this->addToAssertionCount(1);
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
