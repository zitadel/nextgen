<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel\Tests\Port;

use Illuminate\Cache\ArrayStore;
use Illuminate\Cache\Repository;
use Illuminate\Contracts\Cache\Repository as CacheContract;
use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;
use Zitadel\Auth\Laravel\Port\ZitadelLaravelCache;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Testkit\ZitadelCacheContract;

final class ZitadelLaravelCacheTest extends ZitadelCacheContract
{
    #[\Override]
    protected function createCache(): ZitadelCacheInterface
    {
        return new ZitadelLaravelCache(new Repository(new ArrayStore()));
    }

    public function testReportsAFailedReadAsAStoreFailure(): void
    {
        $store = self::createStub(CacheContract::class);
        $store->method('get')->willThrowException(new \RuntimeException('down'));

        $this->expectException(ZitadelStoreUnavailableException::class);
        new ZitadelLaravelCache($store)->get('a');
    }

    public function testReportsAFailedWriteAsAStoreFailure(): void
    {
        $store = self::createStub(CacheContract::class);
        $store->method('put')->willThrowException(new \RuntimeException('down'));

        $this->expectException(ZitadelStoreUnavailableException::class);
        new ZitadelLaravelCache($store)->put('a', 'b', 1);
    }

    public function testReportsARefusedWriteAsAStoreFailure(): void
    {
        $store = self::createStub(CacheContract::class);
        $store->method('put')->willReturn(false);

        $this->expectException(ZitadelStoreUnavailableException::class);
        new ZitadelLaravelCache($store)->put('a', 'b', 1);
    }

    public function testReportsAFailedClaimAsAStoreFailure(): void
    {
        $store = self::createStub(CacheContract::class);
        $store->method('add')->willThrowException(new \RuntimeException('down'));

        $this->expectException(ZitadelStoreUnavailableException::class);
        new ZitadelLaravelCache($store)->addIfAbsent('a', 1);
    }
}
