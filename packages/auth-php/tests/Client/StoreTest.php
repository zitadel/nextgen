<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Client;

use PHPUnit\Framework\Attributes\DataProvider;
use Zitadel\Auth\Client\ZitadelMemoryTokenStore;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Tests\McpTestCase;

final class StoreTest extends McpTestCase
{
    #[DataProvider('memoryTokenStoreProvider')]
    public function testMemoryTokenStore(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function memoryTokenStoreProvider(): iterable
    {
        yield 'gives a value once and not after its life' => [static fn(self $t) => $t->takesAValueOnceAndForgetsOldOnes()];
        yield 'an expired value' => [static fn(self $t) => $t->neverReturnsAnExpiredValue()];
        yield 'drops the oldest record of a user at the limit of the user' => [static fn(self $t) => $t->dropsTheOldestRecordOfAUser()];
        yield 'drops nothing when a record is written again' => [static fn(self $t) => $t->dropsNothingWhenARecordIsWrittenAgain()];
        yield 'frees the place of a taken record' => [static fn(self $t) => $t->freesThePlaceOfATakenRecord()];
        yield 'drops the oldest record at the total limit' => [static fn(self $t) => $t->dropsTheOldestRecordAtTheTotalLimit()];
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

    private function filled(): ZitadelMemoryTokenStore
    {
        $store = new ZitadelMemoryTokenStore();
        $store->putOwned('bob', 'other', '1');
        for ($i = 0; $i < 100; ++$i) {
            $store->putOwned('ada', "k$i", '1');
        }

        return $store;
    }

    private function dropsTheOldestRecordOfAUser(): void
    {
        $store = $this->filled();
        $store->putOwned('ada', 'k100', '1');
        self::assertNull($store->get('k0'));
        self::assertSame('1', $store->get('k1'));
        self::assertSame('1', $store->get('other'));
    }

    private function dropsNothingWhenARecordIsWrittenAgain(): void
    {
        $store = $this->filled();
        $store->putOwned('ada', 'k99', '2');
        self::assertSame('1', $store->get('k0'));
    }

    private function freesThePlaceOfATakenRecord(): void
    {
        $store = $this->filled();
        $store->take('k50');
        $store->putOwned('ada', 'k100', '1');
        self::assertSame('1', $store->get('k0'));
    }

    private function dropsTheOldestRecordAtTheTotalLimit(): void
    {
        $store = new ZitadelMemoryTokenStore();
        for ($i = 0; $i <= 100_000; ++$i) {
            $store->put("k$i", '1');
        }
        self::assertNull($store->get('k0'));
        self::assertSame('1', $store->get('k1'));
    }
}
