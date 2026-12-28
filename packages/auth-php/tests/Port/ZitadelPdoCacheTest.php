<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Port;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;
use Zitadel\Auth\Port\ZitadelAddOutcome;
use Zitadel\Auth\Port\ZitadelPdoCache;
use Zitadel\Auth\Port\ZitadelQuota;
use Zitadel\Auth\Testkit\ZitadelFixedClock;

final class ZitadelPdoCacheTest extends TestCase
{
    public function testAddsOnceAndExpires(): void
    {
        $clock = new ZitadelFixedClock();
        $cache = new ZitadelPdoCache($this->database(), clock: $clock);

        self::assertTrue($cache->addIfAbsent('k', 10));
        self::assertFalse($cache->addIfAbsent('k', 10));
        $cache->put('v', '1', 10);
        $cache->put('v', '2', 10);
        self::assertSame('2', $cache->get('v'));
        $clock->advance(10);
        self::assertNull($cache->get('v'));
        self::assertTrue($cache->addIfAbsent('k', 10));
    }

    public function testFailsWithoutTheTable(): void
    {
        $cache = new ZitadelPdoCache(new \PDO('sqlite::memory:'));
        $this->expectException(ZitadelStoreUnavailableException::class);

        $cache->addIfAbsent('k', 10);
    }

    public function testRefusesAnUnsafeTableName(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelPdoCache($this->database(), 'a; DROP TABLE b');
    }

    public function testReadsByKeyAndDeletesOldRowsByTheirIndex(): void
    {
        $pdo = $this->database();

        self::assertStringContainsString(
            'USING INDEX sqlite_autoindex_zitadel_cache_1',
            $this->plan($pdo, "SELECT value FROM zitadel_cache WHERE cache_key = 'k' AND expires_at > 1"),
        );
        self::assertStringContainsString(
            'INDEX zitadel_cache_expires_at',
            $this->plan($pdo, 'DELETE FROM zitadel_cache WHERE expires_at <= 1'),
        );
        self::assertStringContainsString(
            'INDEX zitadel_cache_owner',
            $this->plan($pdo, "SELECT COUNT(*) FROM zitadel_cache WHERE owner = 'o' AND expires_at > 1"),
        );
    }

    public function testLimitsTheKeysOfAnOwner(): void
    {
        $clock = new ZitadelFixedClock(1000);
        $pdo = $this->database();
        $cache = new ZitadelPdoCache($pdo, clock: $clock);
        $quota = new ZitadelQuota('alice', 1);

        self::assertSame(ZitadelAddOutcome::Added, $cache->addWithinLimit('a', 10, $quota));
        self::assertSame(ZitadelAddOutcome::Present, $cache->addWithinLimit('a', 10, $quota));
        self::assertSame(ZitadelAddOutcome::OverLimit, $cache->addWithinLimit('b', 10, $quota));
        self::assertSame(ZitadelAddOutcome::Added, $cache->addWithinLimit('c', 10, new ZitadelQuota('bob', 1)));
        $clock->advance(10);
        self::assertSame(ZitadelAddOutcome::Added, $cache->addWithinLimit('b', 10, $quota));
        $pdo->exec("DELETE FROM zitadel_cache WHERE cache_key = 'alice'");
        self::assertSame(ZitadelAddOutcome::OverLimit, $cache->addWithinLimit('d', 10, $quota));
    }

    private function plan(\PDO $pdo, string $query): string
    {
        $statement = $pdo->query('EXPLAIN QUERY PLAN ' . $query);
        self::assertNotFalse($statement);

        return implode("\n", array_filter($statement->fetchAll(\PDO::FETCH_COLUMN, 3), is_string(...)));
    }

    private function database(): \PDO
    {
        $pdo = new \PDO('sqlite::memory:');
        $pdo->exec('CREATE TABLE zitadel_cache (cache_key VARCHAR(255) PRIMARY KEY, value TEXT NOT NULL, expires_at BIGINT NOT NULL, owner VARCHAR(255))');
        $pdo->exec('CREATE INDEX zitadel_cache_owner ON zitadel_cache (owner, expires_at)');

        $pdo->exec('CREATE INDEX zitadel_cache_expires_at ON zitadel_cache (expires_at)');

        return $pdo;
    }
}
