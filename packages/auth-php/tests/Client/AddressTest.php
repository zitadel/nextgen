<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Client;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Internal\Address;

final class AddressTest extends TestCase
{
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

    #[DataProvider('sharedPrivateProvider')]
    #[DataProvider('sharedPrivateRestProvider')]
    #[DataProvider('sharedPublicProvider')]
    #[DataProvider('specialAddressProvider')]
    #[DataProvider('specialAddressRestProvider')]
    #[DataProvider('refusedAndTakenProvider')]
    #[DataProvider('classifiedProvider')]
    #[DataProvider('classifiedRestProvider')]
    public function testKnowsWhichAddressesOnlyTheInternetReaches(string $address, bool $public): void
    {
        self::assertSame($public, Address::isPublic($address));
    }

    /** @return iterable<string, array{string, bool}> */
    public static function sharedPrivateProvider(): iterable
    {
        yield 'refuses the shared address 0.0.0.0' => ['0.0.0.0', false];
        yield 'refuses the shared address 0.1.2.3' => ['0.1.2.3', false];
        yield 'refuses the shared address 10.0.0.1' => ['10.0.0.1', false];
        yield 'refuses the shared address 100.64.0.1' => ['100.64.0.1', false];
        yield 'refuses the shared address 100.100.100.200' => ['100.100.100.200', false];
        yield 'refuses the shared address 127.0.0.1' => ['127.0.0.1', false];
        yield 'refuses the shared address 169.254.169.254' => ['169.254.169.254', false];
        yield 'refuses the shared address 172.16.0.1' => ['172.16.0.1', false];
        yield 'refuses the shared address 192.0.0.192' => ['192.0.0.192', false];
        yield 'refuses the shared address 192.0.2.1' => ['192.0.2.1', false];
        yield 'refuses the shared address 192.88.99.1' => ['192.88.99.1', false];
        yield 'refuses the shared address 192.168.1.1' => ['192.168.1.1', false];
        yield 'refuses the shared address 198.18.0.1' => ['198.18.0.1', false];
        yield 'refuses the shared address 198.19.255.1' => ['198.19.255.1', false];
        yield 'refuses the shared address 198.51.100.1' => ['198.51.100.1', false];
        yield 'refuses the shared address 203.0.113.1' => ['203.0.113.1', false];
        yield 'refuses the shared address 224.0.0.1' => ['224.0.0.1', false];
        yield 'refuses the shared address 240.0.0.1' => ['240.0.0.1', false];
    }

    /** @return iterable<string, array{string, bool}> */
    public static function sharedPrivateRestProvider(): iterable
    {
        yield 'refuses the shared address 255.255.255.255' => ['255.255.255.255', false];
        yield 'refuses the shared address ::' => ['::', false];
        yield 'refuses the shared address ::1' => ['::1', false];
        yield 'refuses the shared address ::127.0.0.1' => ['::127.0.0.1', false];
        yield 'refuses the shared address ::ffff:127.0.0.1' => ['::ffff:127.0.0.1', false];
        yield 'refuses the shared address 64:ff9b::a9fe:a9fe' => ['64:ff9b::a9fe:a9fe', false];
        yield 'refuses the shared address 64:ff9b:1::a00:1' => ['64:ff9b:1::a00:1', false];
        yield 'refuses the shared address 100::1' => ['100::1', false];
        yield 'refuses the shared address 2001::1' => ['2001::1', false];
        yield 'refuses the shared address 2001:db8::1' => ['2001:db8::1', false];
        yield 'refuses the shared address 2002:7f00:1::' => ['2002:7f00:1::', false];
        yield 'refuses the shared address 3fff::1' => ['3fff::1', false];
        yield 'refuses the shared address fc00::1' => ['fc00::1', false];
        yield 'refuses the shared address fd00::1' => ['fd00::1', false];
        yield 'refuses the shared address fe80::1' => ['fe80::1', false];
        yield 'refuses the shared address fec0::1' => ['fec0::1', false];
        yield 'refuses the shared address ff02::1' => ['ff02::1', false];
    }

    /** @return iterable<string, array{string, bool}> */
    public static function sharedPublicProvider(): iterable
    {
        yield 'allows the shared address 1.1.1.1' => ['1.1.1.1', true];
        yield 'allows the shared address 8.8.8.8' => ['8.8.8.8', true];
        yield 'allows the shared address 100.128.0.1' => ['100.128.0.1', true];
        yield 'allows the shared address 193.0.0.1' => ['193.0.0.1', true];
        yield 'allows the shared address 2001:4860:4860::8888' => ['2001:4860:4860::8888', true];
        yield 'allows the shared address 2606:4700:4700::1111' => ['2606:4700:4700::1111', true];
    }

    /** @return iterable<string, array{string, bool}> */
    public static function specialAddressProvider(): iterable
    {
        yield 'refuses the special address ::7f00:1' => ['::7f00:1', false];
        yield 'refuses the special address 0:0:0:0:0:ffff:127.0.0.1' => ['0:0:0:0:0:ffff:127.0.0.1', false];
        yield 'refuses the special address 64:ff9b::7f00:1' => ['64:ff9b::7f00:1', false];
        yield 'refuses the special address 64:ff9b:1::a00:1' => ['64:ff9b:1::a00:1', false];
        yield 'refuses the special address 2002:7f00:1::' => ['2002:7f00:1::', false];
        yield 'refuses the special address 2001:0:4136:e378::1' => ['2001:0:4136:e378::1', false];
        yield 'refuses the special address 2001:db8::1' => ['2001:db8::1', false];
        yield 'refuses the special address 3fff::1' => ['3fff::1', false];
        yield 'refuses the special address fec0::1' => ['fec0::1', false];
        yield 'refuses the special address ff02::1' => ['ff02::1', false];
        yield 'refuses the special address 100::1' => ['100::1', false];
        yield 'refuses the special address 192.0.0.192' => ['192.0.0.192', false];
    }

    /** @return iterable<string, array{string, bool}> */
    public static function specialAddressRestProvider(): iterable
    {
        yield 'refuses the special address 192.0.2.1' => ['192.0.2.1', false];
        yield 'refuses the special address 192.88.99.1' => ['192.88.99.1', false];
        yield 'refuses the special address 198.18.0.1' => ['198.18.0.1', false];
        yield 'refuses the special address 198.19.255.255' => ['198.19.255.255', false];
        yield 'refuses the special address 198.51.100.1' => ['198.51.100.1', false];
        yield 'refuses the special address 203.0.113.1' => ['203.0.113.1', false];
        yield 'refuses the special address 224.0.0.1' => ['224.0.0.1', false];
        yield 'refuses the special address 240.0.0.1' => ['240.0.0.1', false];
        yield 'refuses the special address 255.255.255.255' => ['255.255.255.255', false];
        yield 'refuses the special address not an address' => ['not an address', false];
        yield 'refuses the special address fe80::1%en0' => ['fe80::1%en0', false];
    }

    /** @return iterable<string, array{string, bool}> */
    public static function refusedAndTakenProvider(): iterable
    {
        yield 'refuses 127.0.0.1' => ['127.0.0.1', false];
        yield 'refuses 10.1.2.3' => ['10.1.2.3', false];
        yield 'refuses 169.254.169.254' => ['169.254.169.254', false];
        yield 'refuses ::1' => ['::1', false];
        yield 'refuses fd00::1' => ['fd00::1', false];
        yield 'refuses ::ffff:7f00:1' => ['::ffff:7f00:1', false];
        yield 'takes 93.184.216.34' => ['93.184.216.34', true];
        yield 'takes 172.32.0.1' => ['172.32.0.1', true];
        yield 'takes 2606:4700::1111' => ['2606:4700::1111', true];
    }

    /** @return iterable<string, array{string, bool}> */
    public static function classifiedProvider(): iterable
    {
        yield 'classifies 100.63.255.255' => ['100.63.255.255', true];
        yield 'classifies 100.64.0.0' => ['100.64.0.0', false];
        yield 'classifies 100.127.255.255' => ['100.127.255.255', false];
        yield 'classifies 100.128.0.0' => ['100.128.0.0', true];
        yield 'classifies 198.17.255.255' => ['198.17.255.255', true];
        yield 'classifies 198.18.0.0' => ['198.18.0.0', false];
        yield 'classifies 198.19.255.255' => ['198.19.255.255', false];
        yield 'classifies 198.20.0.0' => ['198.20.0.0', true];
        yield 'classifies 224.0.0.1' => ['224.0.0.1', false];
        yield 'classifies ff02::1' => ['ff02::1', false];
        yield 'classifies 64:ff9b::a9fe:a9fe' => ['64:ff9b::a9fe:a9fe', false];
        yield 'classifies 64:ff9b:1::1' => ['64:ff9b:1::1', false];
    }

    /** @return iterable<string, array{string, bool}> */
    public static function classifiedRestProvider(): iterable
    {
        yield 'classifies 2002:7f00:1::' => ['2002:7f00:1::', false];
        yield 'classifies ::ffff:100.64.0.1' => ['::ffff:100.64.0.1', false];
        yield 'classifies ::ffff:8.8.8.8' => ['::ffff:8.8.8.8', false];
        yield 'classifies 2606:4700::1111' => ['2606:4700::1111', true];
        yield 'classifies 172.32.0.1' => ['172.32.0.1', true];
        yield 'classifies ::7f00:1' => ['::7f00:1', false];
        yield 'classifies 0:0:0:0:0:ffff:127.0.0.1' => ['0:0:0:0:0:ffff:127.0.0.1', false];
        yield 'classifies 64:ff9b::7f00:1' => ['64:ff9b::7f00:1', false];
        yield 'classifies 2001:0:4136:e378::1' => ['2001:0:4136:e378::1', false];
        yield 'classifies not an address' => ['not an address', false];
        yield 'classifies fe80::1%en0' => ['fe80::1%en0', false];
    }

}
