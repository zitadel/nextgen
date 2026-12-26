<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Mcp;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Mcp\ZitadelMemoryTokenStore;
use Zitadel\Auth\Testkit\ZitadelFixedClock;

final class ZitadelMemoryTokenStoreTest extends TestCase
{
    public function testTakesAValueOnceAndForgetsOldOnes(): void
    {
        $clock = new ZitadelFixedClock();
        $store = new ZitadelMemoryTokenStore(2, $clock);
        $store->put('a', '1', 10);
        self::assertSame('1', $store->take('a'));
        self::assertNull($store->take('a'));
        $store->put('b', '2', 10);
        $clock->advance(10);
        self::assertNull($store->get('b'));
        $store->put('c', '3');
        $store->put('d', '4');
        $store->put('e', '5');
        self::assertNull($store->get('c'));
    }
}
