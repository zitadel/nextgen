<?php

declare(strict_types=1);

namespace Zitadel\Auth\Testkit;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Credential\ZitadelCredentialInterface;
use Zitadel\Auth\Credential\ZitadelTokenRequest;

/**
 * The rules of a client credential.
 *
 * Extend this class and return your implementation from the factory.
 */
abstract class ZitadelCredentialContract extends TestCase
{
    abstract protected function createCredential(): ZitadelCredentialInterface;

    public function testAddsItsProofAndKeepsTheRequest(): void
    {
        $request = new ZitadelTokenRequest(new \Uri\Rfc3986\Uri('https://login.test/token'), ['grant_type' => 'x']);

        $signed = $this->createCredential()->authenticate($request);

        self::assertSame('https://login.test/token', $signed->endpoint->toString());
        self::assertSame('x', $signed->parameters['grant_type'] ?? null);
        self::assertTrue(
            isset($signed->parameters['client_id']) || $signed->headers !== [],
            'The request names the client.',
        );
    }
}
