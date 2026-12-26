<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Internal;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Internal\Address;

final class AddressTest extends TestCase
{
    public function testKnowsLoopbackAndPublicAddresses(): void
    {
        self::assertTrue(Address::isLoopback('localhost'));
        self::assertTrue(Address::isLoopback('127.9.9.9'));
        self::assertTrue(Address::isLoopback('[0:0:0:0:0:0:0:1]'));
        self::assertFalse(Address::isLoopback('127.example.com'));
        self::assertTrue(Address::isPublic('93.184.216.34'));
        foreach (['10.0.0.1', '192.168.1.1', '169.254.169.254', 'fd00::1', '127.0.0.1', '::1'] as $private) {
            self::assertFalse(Address::isPublic($private), $private);
        }
    }
}
