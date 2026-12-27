<?php

declare(strict_types=1);

namespace Zitadel\Auth\Testkit;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Client\ZitadelRegistrationInterface;
use Zitadel\Auth\Metadata\ZitadelServerMetadata;

/**
 * The rules of a client registration.
 *
 * Extend this class and return your implementation from the factory.
 */
abstract class ZitadelRegistrationContract extends TestCase
{
    abstract protected function createRegistration(): ZitadelRegistrationInterface;

    /** The metadata of a server that the registration knows. */
    abstract protected function createServer(): ZitadelServerMetadata;

    public function testGivesTheSameClientEveryTime(): void
    {
        $registration = $this->createRegistration();
        $client = $registration->client($this->createServer());

        self::assertNotNull($client);
        self::assertSame($client->clientId->value, $registration->client($this->createServer())?->clientId->value);
    }
}
