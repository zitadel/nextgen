<?php

declare(strict_types=1);

namespace Zitadel\Auth\Testkit;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Session\ZitadelUserSessionRecord;
use Zitadel\Auth\Session\ZitadelUserSessionStoreInterface;

/**
 * The rules of a session store.
 *
 * Extend this class and return your implementation from the factory.
 */
abstract class ZitadelUserSessionStoreContract extends TestCase
{
    /** Every call gives a new, empty store. */
    abstract protected function createStore(): ZitadelUserSessionStoreInterface;

    protected function record(string $id, string $data = 'data', string $user = 'u'): ZitadelUserSessionRecord
    {
        return new ZitadelUserSessionRecord(new ZitadelSessionId($id), new ZitadelUserId($user), $data, 4_000_000_000);
    }

    public function testKeepsARecordUntilItIsDeleted(): void
    {
        $store = $this->createStore();
        self::assertNull($store->read(new ZitadelSessionId('1')));
        $store->create($this->record('1'));
        self::assertTrue($store->updateIfPresent($this->record('1', 'new')));
        self::assertSame('new', $store->read(new ZitadelSessionId('1'))?->data);
        $store->delete(new ZitadelSessionId('1'));
        self::assertNull($store->read(new ZitadelSessionId('1')));
    }

    public function testDoesNotBringADeletedRecordBack(): void
    {
        $store = $this->createStore();

        self::assertFalse($store->updateIfPresent($this->record('1')));
        self::assertNull($store->read(new ZitadelSessionId('1')));
    }
}
