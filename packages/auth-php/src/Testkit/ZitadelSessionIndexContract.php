<?php

declare(strict_types=1);

namespace Zitadel\Auth\Testkit;

use Zitadel\Auth\Identifier\ZitadelServerSessionId;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Session\ZitadelSessionIndexInterface;
use Zitadel\Auth\Session\ZitadelUserSessionRecord;
use Zitadel\Auth\Session\ZitadelUserSessionStoreInterface;

/**
 * The rules of a session store that can end sessions by user and by server session. It includes the
 * rules of every session store.
 */
abstract class ZitadelSessionIndexContract extends ZitadelUserSessionStoreContract
{
    abstract protected function createIndex(): ZitadelUserSessionStoreInterface&ZitadelSessionIndexInterface;

    #[\Override]
    protected function createStore(): ZitadelUserSessionStoreInterface
    {
        return $this->createIndex();
    }

    public function testDeletesByUserAndByServerSessionOnly(): void
    {
        $store = $this->createIndex();
        $store->create($this->record('1'));
        $store->create(new ZitadelUserSessionRecord(
            new ZitadelSessionId('2'),
            new ZitadelUserId('v'),
            'data',
            4_000_000_000,
            new ZitadelServerSessionId('sid'),
        ));
        $store->create($this->record('3', user: 'w'));

        $store->deleteByUser(new ZitadelUserId('u'));
        $store->deleteByServerSession(new ZitadelServerSessionId('sid'));

        self::assertNull($store->read(new ZitadelSessionId('1')));
        self::assertNull($store->read(new ZitadelSessionId('2')));
        self::assertNotNull($store->read(new ZitadelSessionId('3')));
    }
}
