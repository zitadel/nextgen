<?php

declare(strict_types=1);

namespace Zitadel\Auth\Testkit;

use PHPUnit\Framework\TestCase;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Logout\ZitadelLogoutReceiverInterface;

/**
 * The rules of a receiver of logout messages.
 *
 * Extend this class and return your implementation from the factory.
 */
abstract class ZitadelLogoutReceiverContract extends TestCase
{
    abstract protected function createReceiver(): ZitadelLogoutReceiverInterface;

    /** A POST request with this body. */
    abstract protected function createRequest(string $body): ServerRequestInterface;

    public function testRefusesAForgedMessage(): void
    {
        foreach (['', 'logout_token=forged'] as $body) {
            $response = $this->createReceiver()->receive($this->createRequest($body));

            self::assertSame(400, $response->getStatusCode());
            self::assertSame('no-store', $response->getHeaderLine('Cache-Control'));
        }
    }
}
