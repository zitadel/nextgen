<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Port;

use PHPUnit\Framework\Attributes\RequiresPhpExtension;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;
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
}
