<?php

declare(strict_types=1);

namespace Zitadel\Auth\Testkit;

use PHPUnit\Framework\TestCase;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Proof\ZitadelProofCheckerInterface;

/**
 * The rules of a proof checker.
 *
 * Extend this class and return your implementation from the factory.
 */
abstract class ZitadelProofCheckerContract extends TestCase
{
    abstract protected function createChecker(): ZitadelProofCheckerInterface;

    /** A request that carries no proof. */
    abstract protected function createRequest(): ServerRequestInterface;

    public function testRefusesARequestWithoutAProof(): void
    {
        $this->expectException(ZitadelAuthException::class);

        $this->createChecker()->check($this->createRequest(), new ZitadelClaims(['cnf' => ['jkt' => 'x']]));
    }
}
