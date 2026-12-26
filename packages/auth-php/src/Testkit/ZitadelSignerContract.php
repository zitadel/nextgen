<?php

declare(strict_types=1);

namespace Zitadel\Auth\Testkit;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Jose\ZitadelSignerInterface;
use Zitadel\Auth\Jose\ZitadelStandardAlgorithms;

/**
 * The rules of a signer.
 *
 * Extend this class and return your implementation from the factory.
 */
abstract class ZitadelSignerContract extends TestCase
{
    abstract protected function createSigner(): ZitadelSignerInterface;

    public function testSignsWhatItsPublicKeyVerifies(): void
    {
        $signer = $this->createSigner();
        $key = $signer->publicKey();
        self::assertNotNull($key->algorithm, 'The public key names its algorithm.');
        $algorithm = ZitadelStandardAlgorithms::named($key->algorithm);
        self::assertNotNull($algorithm);

        self::assertTrue($algorithm->verify($key, 'data', $signer->sign('data')));
        self::assertFalse($algorithm->verify($key, 'other', $signer->sign('data')));
    }
}
