<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel\Tests\Port;

use Illuminate\Cache\ArrayStore;
use Illuminate\Cache\Repository;
use Illuminate\Contracts\Cache\Repository as CacheContract;
use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Laravel\Port\ZitadelLaravelLocker;
use Zitadel\Auth\Laravel\Port\ZitadelLaravelSessionStore;
use Zitadel\Auth\Session\ZitadelSessionIndexInterface;
use Zitadel\Auth\Session\ZitadelUserSessionRecord;
use Zitadel\Auth\Session\ZitadelUserSessionStoreInterface;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Testkit\ZitadelSessionIndexContract;

final class ZitadelLaravelSessionStoreTest extends ZitadelSessionIndexContract
{
    #[\Override]
    protected function createIndex(): ZitadelUserSessionStoreInterface&ZitadelSessionIndexInterface
    {
        $cache = new Repository(new ArrayStore());

        return new ZitadelLaravelSessionStore($cache, new ZitadelLaravelLocker($cache));
    }

    public function testDoesNotKeepAnExpiredRecord(): void
    {
        $cache = new Repository(new ArrayStore());
        $store = new ZitadelLaravelSessionStore($cache, new ZitadelLaravelLocker($cache), new ZitadelFixedClock(100));

        $store->create(new ZitadelUserSessionRecord(new ZitadelSessionId('1'), new ZitadelUserId('u'), 'data', 100));

        self::assertNull($store->read(new ZitadelSessionId('1')));
    }

    public function testReportsAFailedReadAsAStoreFailure(): void
    {
        $cache = self::createStub(CacheContract::class);
        $cache->method('get')->willThrowException(new \RuntimeException('down'));
        $store = new ZitadelLaravelSessionStore($cache, new ZitadelLaravelLocker(new Repository(new ArrayStore())));

        $this->expectException(ZitadelStoreUnavailableException::class);
        $store->read(new ZitadelSessionId('1'));
    }

    public function testReportsASessionThatTheCacheKeptAsAStoreFailure(): void
    {
        $cache = self::createStub(CacheContract::class);
        $cache->method('has')->willReturn(true);
        $store = new ZitadelLaravelSessionStore($cache, new ZitadelLaravelLocker(new Repository(new ArrayStore())));

        $this->expectException(ZitadelStoreUnavailableException::class);
        $store->delete(new ZitadelSessionId('1'));
    }

    public function testReportsARefusedWriteAsAStoreFailure(): void
    {
        $cache = self::createStub(CacheContract::class);
        $cache->method('put')->willReturn(false);
        $store = new ZitadelLaravelSessionStore($cache, new ZitadelLaravelLocker(new Repository(new ArrayStore())));

        $this->expectException(ZitadelStoreUnavailableException::class);
        $store->create($this->record('1'));
    }
}
