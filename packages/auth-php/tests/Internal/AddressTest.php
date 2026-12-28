<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Internal;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Internal\Address;
use Zitadel\Auth\Tests\RecordsVectors;
use Zitadel\Auth\Tests\Vectors;

final class AddressTest extends TestCase
{
    use RecordsVectors;

    public function testKnowsLoopbackAndPublicAddresses(): void
    {
        self::assertTrue(Address::isLoopback('localhost'));
        self::assertFalse(Address::isLoopback('127.9.9.9'));
        self::assertTrue(Address::isLoopback('[0:0:0:0:0:0:0:1]'));
        self::assertFalse(Address::isLoopback('127.example.com'));
        self::assertTrue(Address::isPublic('93.184.216.34'));
        foreach (['10.0.0.1', '192.168.1.1', '169.254.169.254', 'fd00::1', '127.0.0.1', '::1'] as $private) {
            self::assertFalse(Address::isPublic($private), $private);
        }
    }

    #[DataProvider('addresses')]
    public function testKnowsWhichAddressesOnlyTheInternetReaches(string $address, bool $public): void
    {
        self::assertSame($public, Address::isPublic($address));
    }

    /** @return iterable<string, array{string, bool}> */
    public static function addresses(): iterable
    {
        $cases = [
            '100.63.255.255' => true, '100.64.0.0' => false, '100.127.255.255' => false, '100.128.0.0' => true,
            '198.17.255.255' => true, '198.18.0.0' => false, '198.19.255.255' => false, '198.20.0.0' => true,
            '224.0.0.1' => false, 'ff02::1' => false,
            '64:ff9b::a9fe:a9fe' => false, '64:ff9b:1::1' => false, '2002:7f00:1::' => false,
            '::ffff:100.64.0.1' => false, '::ffff:8.8.8.8' => false, '2606:4700::1111' => true,
        ];
        foreach ($cases as $address => $public) {
            yield $address => [$address, $public];
        }
        foreach (['private' => false, 'public' => true] as $list => $public) {
            foreach (Vectors::texts('addresses', $list) as $label => [$address]) {
                yield $label => [$address, $public];
            }
        }
    }
}
