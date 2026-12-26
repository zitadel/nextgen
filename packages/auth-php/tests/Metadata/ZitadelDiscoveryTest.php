<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Metadata;

use PHPUnit\Framework\Attributes\DataProvider;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Metadata\ZitadelDiscovery;
use Zitadel\Auth\Tests\AuthTestCase;

final class ZitadelDiscoveryTest extends AuthTestCase
{
    public function testReadsTheDocumentOnce(): void
    {
        $discovery = new ZitadelDiscovery($this->issuer->issuer, $this->http(), $this->cache);
        $discovery->metadata();
        $discovery->metadata();

        self::assertCount(1, $this->issuer->requests);
    }

    public function testRefusesAMissingDocument(): void
    {
        $this->issuer->answer('/.well-known/openid-configuration', [], 404);
        $this->expectException(ZitadelServerRefusedException::class);

        new ZitadelDiscovery($this->issuer->issuer, $this->http(), $this->cache)->metadata();
    }

    public function testFallsBackToTheAuthorizationServerDocument(): void
    {
        $this->issuer->answer('/.well-known/openid-configuration', [], 404);
        $this->issuer->answer('/.well-known/oauth-authorization-server', ['issuer' => $this->issuer->issuer->value]);

        $metadata = new ZitadelDiscovery($this->issuer->issuer, $this->http(), $this->cache)->metadata();

        self::assertSame($this->issuer->issuer->value, $metadata->issuer->value);
    }

    /** @return iterable<array{int, int}> */
    public static function outages(): iterable
    {
        yield [503, 404];
        yield [404, 503];
    }

    #[DataProvider('outages')]
    public function testAnOutageIsNotAMissingDocument(int $first, int $second): void
    {
        $this->issuer->answer('/.well-known/openid-configuration', [], $first);
        $this->issuer->answer('/.well-known/oauth-authorization-server', [], $second);
        $this->expectException(ZitadelServerUnavailableException::class);

        new ZitadelDiscovery($this->issuer->issuer, $this->http(), $this->cache)->metadata();
    }
}
