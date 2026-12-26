<?php

declare(strict_types=1);

namespace Zitadel\Auth\Testkit;

use PHPUnit\Framework\TestCase;
use Psr\Http\Message\RequestInterface;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Proof\ZitadelProofSenderInterface;

/**
 * The rules of a proof sender.
 *
 * Extend this class and return your implementation from the factory.
 */
abstract class ZitadelProofSenderContract extends TestCase
{
    abstract protected function createSender(): ZitadelProofSenderInterface;

    abstract protected function createRequest(): RequestInterface;

    public function testAddsAProofAndKeepsTheRequest(): void
    {
        $request = $this->createRequest();

        $proven = $this->createSender()->prove($request, new ZitadelAccessToken('token'));

        self::assertSame($request->getMethod(), $proven->getMethod());
        self::assertSame((string) $request->getUri(), (string) $proven->getUri());
        self::assertGreaterThan(count($request->getHeaders()), count($proven->getHeaders()));
    }
}
