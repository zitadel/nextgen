<?php

declare(strict_types=1);

namespace Zitadel\Auth\Testkit;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Client\ZitadelTokenStoreInterface;

/**
 * The rules of a token store.
 *
 * Extend this class and return your implementation from the factory.
 */
abstract class ZitadelTokenStoreContract extends TestCase
{
    /** Every call gives a new, empty store. */
    abstract protected function createStore(): ZitadelTokenStoreInterface;

    public function testKeepsAValueUntilItIsTaken(): void
    {
        $store = $this->createStore();
        self::assertNull($store->get('a'));
        $store->put('a', 'one');
        $store->put('a', 'two', 60);
        self::assertSame('two', $store->get('a'));
        self::assertSame('two', $store->take('a'));
        self::assertNull($store->take('a'));
        self::assertNull($store->get('a'));
    }
}
