<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Client;

use PHPUnit\Framework\Attributes\DataProvider;
use Zitadel\Auth\Client\ZitadelMemoryTokenStore;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Tests\McpTestCase;

final class StoreTest extends McpTestCase
{
    #[DataProvider('memoryTokenStoreCases')]
    public function testMemoryTokenStore(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function memoryTokenStoreCases(): iterable
    {
        yield 'takes once and forgets old ones' => [static fn(self $t) => $t->takesAValueOnceAndForgetsOldOnes()];
        yield 'an expired value' => [static fn(self $t) => $t->neverReturnsAnExpiredValue()];
    }

    private function takesAValueOnceAndForgetsOldOnes(): void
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

    private function neverReturnsAnExpiredValue(): void
    {
        $store = new ZitadelMemoryTokenStore();
        $store->put('old', '1', -1);

        self::assertNull($store->get('old'));
    }
}
