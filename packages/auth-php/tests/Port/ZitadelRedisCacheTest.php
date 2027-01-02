<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Port;

use PHPUnit\Framework\Attributes\RequiresPhpExtension;
use PHPUnit\Framework\Attributes\TestWith;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;
use Zitadel\Auth\Port\ZitadelAddOutcome;
use Zitadel\Auth\Port\ZitadelQuota;
use Zitadel\Auth\Port\ZitadelRedisCache;

final class ZitadelRedisCacheTest extends TestCase
{
    #[RequiresPhpExtension('redis')]
    public function testUsesAnAtomicSetAndFailsClosed(): void
    {
        $redis = self::createMock(\Redis::class);
        $redis->expects(self::once())->method('set')->with('k', '1', ['NX', 'EX' => 10])->willReturn(false);
        $redis->method('get')->willThrowException(new \RedisException('down'));
        $cache = new ZitadelRedisCache($redis);

        self::assertFalse($cache->addIfAbsent('k', 10));
        $this->expectException(ZitadelStoreUnavailableException::class);
        $cache->get('k');
    }

    #[RequiresPhpExtension('redis')]
    #[TestWith(['added', ZitadelAddOutcome::Added])]
    #[TestWith(['present', ZitadelAddOutcome::Present])]
    #[TestWith(['over_limit', ZitadelAddOutcome::OverLimit])]
    public function testAddsWithinTheLimitByOneScript(string $answer, ZitadelAddOutcome $outcome): void
    {
        $redis = self::createMock(\Redis::class);
        $redis->expects(self::once())->method('eval')->with(self::isString(), ['k', 'o', 10, 3], 2)->willReturn($answer);

        self::assertSame($outcome, new ZitadelRedisCache($redis)->addWithinLimit('k', 10, new ZitadelQuota('o', 3)));
    }

    #[RequiresPhpExtension('redis')]
    public function testFailsClosedWhenTheScriptFails(): void
    {
        $redis = self::createStub(\Redis::class);
        $redis->method('eval')->willReturn(false);
        $this->expectException(ZitadelStoreUnavailableException::class);

        new ZitadelRedisCache($redis)->addWithinLimit('k', 10, new ZitadelQuota('o', 3));
    }

    #[RequiresPhpExtension('redis')]
    public function testFailsClosedWhenTheScriptCannotRun(): void
    {
        $redis = self::createStub(\Redis::class);
        $redis->method('eval')->willThrowException(new \RedisException('down'));
        $this->expectException(ZitadelStoreUnavailableException::class);

        new ZitadelRedisCache($redis)->addWithinLimit('k', 10, new ZitadelQuota('o', 3));
    }
}
