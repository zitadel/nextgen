<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Port;

use PHPUnit\Framework\TestCase;
use Psr\Clock\ClockInterface;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Port\ZitadelMemoryCache;

final class ZitadelMemoryCacheTest extends TestCase
{
    private int $now = 1000;

    public function testReturnsAnEntryUntilItExpires(): void
    {
        $cache = $this->cache();
        $cache->put('a', 'one', 10);

        $this->now = 1009;
        self::assertSame('one', $cache->get('a'));
        $this->now = 1010;
        self::assertNull($cache->get('a'));
    }

    public function testClaimsAKeyOnlyOnce(): void
    {
        $cache = $this->cache();

        self::assertTrue($cache->addIfAbsent('a', 10));
        self::assertFalse($cache->addIfAbsent('a', 10));
        $this->now = 1010;
        self::assertTrue($cache->addIfAbsent('a', 10));
    }

    public function testDropsTheOldestEntryWhenFull(): void
    {
        $cache = $this->cache(2);
        $cache->put('a', '1', 100);
        $cache->put('b', '2', 100);
        $cache->put('c', '3', 100);

        self::assertNull($cache->get('a'));
        self::assertSame('2', $cache->get('b'));
        self::assertSame('3', $cache->get('c'));
    }

    public function testDropsExpiredEntriesBeforeLiveOnes(): void
    {
        $cache = $this->cache(2);
        $cache->put('a', '1', 100);
        $cache->put('b', '2', 1);
        $this->now = 1001;
        $cache->put('c', '3', 100);

        self::assertSame('1', $cache->get('a'));
    }

    public function testRefusesARoomForNothing(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelMemoryCache(0);
    }

    private function cache(int $max = 10): ZitadelMemoryCache
    {
        $clock = self::createStub(ClockInterface::class);
        $clock->method('now')->willReturnCallback(fn() => new \DateTimeImmutable('@' . $this->now));

        return new ZitadelMemoryCache($max, $clock);
    }

    public function testNeverDropsAClaimToMakeRoom(): void
    {
        $cache = new ZitadelMemoryCache(2);

        self::assertTrue($cache->addIfAbsent('a', 60));
        $cache->put('value', 'v', 60);
        self::assertTrue($cache->addIfAbsent('b', 60));
        self::assertNull($cache->get('value'));
        self::assertFalse($cache->addIfAbsent('c', 60));
        self::assertFalse($cache->addIfAbsent('a', 60));
    }
}
