<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Session;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Identifier\ZitadelServerSessionId;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Session\ZitadelMemoryStore;
use Zitadel\Auth\Session\ZitadelUserSessionRecord;

final class ZitadelMemoryStoreTest extends TestCase
{
    public function testDeletesByUserAndByServerSession(): void
    {
        $store = new ZitadelMemoryStore();
        $first = new ZitadelUserSessionRecord(new ZitadelSessionId('1'), new ZitadelUserId('u'), 'd', 9);
        $second = new ZitadelUserSessionRecord(new ZitadelSessionId('2'), new ZitadelUserId('v'), 'd', 9, new ZitadelServerSessionId('sid'));
        self::assertFalse($store->updateIfPresent($first));
        $store->create($first);
        $store->create($second);
        self::assertTrue($store->updateIfPresent($first));

        $store->deleteByUser(new ZitadelUserId('u'));
        $store->deleteByServerSession(new ZitadelServerSessionId('sid'));

        self::assertNull($store->read($first->id));
        self::assertNull($store->read($second->id));
    }
}
