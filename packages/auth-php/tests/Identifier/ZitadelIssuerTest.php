<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Identifier;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Identifier\ZitadelIssuer;

final class ZitadelIssuerTest extends TestCase
{
    #[DataProvider('accepted')]
    public function testKeepsTheTextAsWritten(string $address): void
    {
        self::assertSame($address, (string) new ZitadelIssuer($address));
        $uri = new \Uri\Rfc3986\Uri($address);
        self::assertSame($uri->toRawString(), new ZitadelIssuer($uri)->value);
    }

    /** @return iterable<array{string}> */
    public static function accepted(): iterable
    {
        yield ['https://acme.zitadel.cloud'];
        yield ['https://ACME.zitadel.cloud/'];
        yield ['http://localhost:8080'];
        yield ['http://127.0.0.1'];
        yield ['http://[::1]:9000/path'];
    }

    #[DataProvider('refused')]
    public function testRefusesAnUnacceptableAddress(string $address): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelIssuer($address);
    }

    /** @return iterable<array{string}> */
    public static function refused(): iterable
    {
        yield ['not a url'];
        yield ['/relative'];
        yield ['ftp://example.com'];
        yield ['http://example.com'];
        yield ['https://example.com/#x'];
        yield [''];
        yield ['https://example.com/?a=1'];
    }
}
