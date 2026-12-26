<?php

declare(strict_types=1);

namespace Zitadel\Auth\Testkit;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Dialect\ZitadelExpectation;
use Zitadel\Auth\Dialect\ZitadelTokenVerifierInterface;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Identifier\ZitadelAudience;

/**
 * The rules of a token verifier.
 *
 * Extend this class and return your implementation from the factory.
 */
abstract class ZitadelTokenVerifierContract extends TestCase
{
    abstract protected function createVerifier(): ZitadelTokenVerifierInterface;

    abstract protected function createExpectation(): ZitadelExpectation;

    /** A token that meets the expectation. */
    abstract protected function createToken(): ZitadelAccessToken;

    public function testAcceptsAGoodToken(): void
    {
        $principal = $this->createVerifier()->verify($this->createToken(), $this->createExpectation());

        self::assertNotSame('', $principal->id->value);
    }

    public function testRefusesAForgedToken(): void
    {
        $this->expectException(ZitadelAuthException::class);

        $this->createVerifier()->verify(new ZitadelAccessToken('forged'), $this->createExpectation());
    }

    public function testRefusesATokenForAnotherAudience(): void
    {
        $want = $this->createExpectation();
        $this->expectException(ZitadelAuthException::class);

        $this->createVerifier()->verify(
            $this->createToken(),
            new ZitadelExpectation($want->issuer, [new ZitadelAudience('https://other.invalid')], $want->tokenType),
        );
    }
}
