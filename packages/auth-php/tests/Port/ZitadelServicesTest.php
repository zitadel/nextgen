<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Port;

use Nyholm\Psr7\Factory\Psr17Factory;
use PHPUnit\Framework\TestCase;
use Psr\Clock\ClockInterface;
use Psr\Http\Client\ClientInterface;
use Psr\Log\NullLogger;
use Random\Engine\Secure;
use Zitadel\Auth\Port\ZitadelFileLocker;
use Zitadel\Auth\Port\ZitadelHttp;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Port\ZitadelServices;

final class ZitadelServicesTest extends TestCase
{
    public function testKeepsEveryPart(): void
    {
        $http = ZitadelHttp::from(self::createStub(ClientInterface::class), new Psr17Factory());
        $clock = self::createStub(ClockInterface::class);
        $random = new Secure();
        $cache = new ZitadelMemoryCache();
        $locker = new ZitadelFileLocker();
        $logger = new NullLogger();
        $services = new ZitadelServices($http, $clock, $random, $cache, $locker, $logger);

        self::assertSame(
            [$http, $clock, $random, $cache, $locker, $logger],
            [
                $services->http,
                $services->clock,
                $services->random,
                $services->cache,
                $services->locker,
                $services->logger,
            ],
        );
    }
}
