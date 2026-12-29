<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Client;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Internal\Address;

final class AddressTest extends TestCase
{
    private const array PUBLIC_ADDRESSES = [
        '1.1.1.1',
        '8.8.8.8',
        '100.128.0.1',
        '193.0.0.1',
        '2001:4860:4860::8888',
        '2606:4700:4700::1111',
    ];

    private const array PRIVATE_ADDRESSES = [
        '0.0.0.0',
        '0.1.2.3',
        '10.0.0.1',
        '100.64.0.1',
        '100.100.100.200',
        '127.0.0.1',
        '169.254.169.254',
        '172.16.0.1',
        '192.0.0.192',
        '192.0.2.1',
        '192.88.99.1',
        '192.168.1.1',
        '198.18.0.1',
        '198.19.255.1',
        '198.51.100.1',
        '203.0.113.1',
        '224.0.0.1',
        '240.0.0.1',
        '255.255.255.255',
        '::',
        '::1',
        '::127.0.0.1',
        '::ffff:127.0.0.1',
        '64:ff9b::a9fe:a9fe',
        '64:ff9b:1::a00:1',
        '100::1',
        '2001::1',
        '2001:db8::1',
        '2002:7f00:1::',
        '3fff::1',
        'fc00::1',
        'fd00::1',
        'fe80::1',
        'fec0::1',
        'ff02::1',
    ];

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
            '172.32.0.1' => true, '::7f00:1' => false, '0:0:0:0:0:ffff:127.0.0.1' => false,
            '64:ff9b::7f00:1' => false, '2001:0:4136:e378::1' => false, 'not an address' => false,
            'fe80::1%en0' => false,
        ];
        foreach ($cases as $address => $public) {
            yield $address => [$address, $public];
        }
        foreach (self::PRIVATE_ADDRESSES as $address) {
            yield 'refuses the shared address ' . $address => [$address, false];
        }
        foreach (self::PUBLIC_ADDRESSES as $address) {
            yield 'allows the shared address ' . $address => [$address, true];
        }
    }
}
