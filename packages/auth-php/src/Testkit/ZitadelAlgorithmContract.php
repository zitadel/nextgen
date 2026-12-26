<?php

declare(strict_types=1);

namespace Zitadel\Auth\Testkit;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Jose\ZitadelAlgorithmInterface;
use Zitadel\Auth\Jose\ZitadelSignerInterface;

/**
 * The rules of a signature algorithm.
 *
 * Extend this class and return your implementation from the factory.
 */
abstract class ZitadelAlgorithmContract extends TestCase
{
    abstract protected function createAlgorithm(): ZitadelAlgorithmInterface;

    /** A signer whose signatures the algorithm accepts. */
    abstract protected function createSigner(): ZitadelSignerInterface;

    public function testAcceptsASignatureOfItsKey(): void
    {
        $signer = $this->createSigner();

        self::assertNotSame('', $this->createAlgorithm()->name());
        self::assertTrue($this->createAlgorithm()->verify($signer->publicKey(), 'data', $signer->sign('data')));
    }

    public function testRefusesOtherDataAndOtherKeys(): void
    {
        $signer = $this->createSigner();
        $signature = $signer->sign('data');

        self::assertFalse($this->createAlgorithm()->verify($signer->publicKey(), 'other', $signature));
        self::assertFalse($this->createAlgorithm()->verify($this->createSigner()->publicKey(), 'data', $signature));
        self::assertFalse($this->createAlgorithm()->verify($signer->publicKey(), 'data', ''));
    }
}
