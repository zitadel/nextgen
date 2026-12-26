<?php

declare(strict_types=1);

namespace Zitadel\Auth\Testkit;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Port\ZitadelCacheInterface;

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
}
