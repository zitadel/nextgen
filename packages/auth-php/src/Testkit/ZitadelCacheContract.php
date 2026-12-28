<?php

declare(strict_types=1);

namespace Zitadel\Auth\Testkit;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Port\ZitadelAddOutcome;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelQuota;

/**
 * The rules of a cache.
 *
 * Extend this class and return your implementation from the factory.
 */
abstract class ZitadelCacheContract extends TestCase
{
    /** Every call gives a new, empty cache. */
    abstract protected function createCache(): ZitadelCacheInterface;

    public function testGivesBackWhatWasPut(): void
    {
        $cache = $this->createCache();
        self::assertNull($cache->get('a'));
        $cache->put('a', "one\0\xff", 60);
        self::assertSame("one\0\xff", $cache->get('a'));
        $cache->put('a', 'two', 60);
        self::assertSame('two', $cache->get('a'));
    }

    public function testAddsAKeyOnce(): void
    {
        $cache = $this->createCache();
        $added = 0;
        for ($i = 0; $i < 1000; $i++) {
            $added += $cache->addIfAbsent('once', 60) ? 1 : 0;
        }

        self::assertSame(1, $added);
        self::assertTrue($cache->addIfAbsent('other', 60));
    }

    public function testAddsExactlyTheLimitOf100ParallelKeysOfOneOwner(): void
    {
        $cache = $this->createCache();
        $quota = new ZitadelQuota('owner', 10);
        $outcomes = [];
        for ($i = 0; $i < 100; $i++) {
            $outcomes[] = $cache->addWithinLimit('key-' . $i, 60, $quota)->value;
        }

        self::assertSame(['added' => 10, 'over_limit' => 90], array_count_values($outcomes));
    }

    public function testFindsAPresentKeyAtTheLimitAndKeepsOtherOwnersFree(): void
    {
        $cache = $this->createCache();
        $quota = new ZitadelQuota('owner', 1);
        self::assertSame(ZitadelAddOutcome::Added, $cache->addWithinLimit('a', 60, $quota));
        self::assertSame(ZitadelAddOutcome::Present, $cache->addWithinLimit('a', 60, $quota));
        self::assertSame(ZitadelAddOutcome::OverLimit, $cache->addWithinLimit('b', 60, $quota));
        self::assertSame(ZitadelAddOutcome::Present, $cache->addWithinLimit('a', 60, $quota));
        self::assertSame(ZitadelAddOutcome::Added, $cache->addWithinLimit('c', 60, new ZitadelQuota('other', 1)));
    }

    public function testDoesNotCountAnExpiredKey(): void
    {
        $cache = $this->createCache();
        $quota = new ZitadelQuota('owner', 1);
        $cache->addWithinLimit('a', 1, $quota);
        usleep(1_100_000);

        self::assertSame(ZitadelAddOutcome::Added, $cache->addWithinLimit('b', 1, $quota));
    }
}
