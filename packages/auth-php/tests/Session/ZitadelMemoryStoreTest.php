<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Session;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Session\ZitadelMemoryStore;
use Zitadel\Auth\Session\ZitadelUserSessionRecord;

final class ZitadelMemoryStoreTest extends TestCase
{
    private const int LIVE_RECORDS = 100000;

    private const int PER_USER = 100;

    public function testExpiredRecordIsRemovedOnCreate(): void
    {
        $store = new ZitadelMemoryStore();
        $store->create(self::record('expired', 'ada', time() - 1));

        $store->create(self::record('fresh', 'bob', time() + 3600));

        self::assertNull($store->read(new ZitadelSessionId('expired')));
        self::assertNotNull($store->read(new ZitadelSessionId('fresh')));
    }

    public function testOldestRecordOfAUserIsDroppedAtTheUserLimit(): void
    {
        $store = new ZitadelMemoryStore();
        for ($i = 0; $i <= self::PER_USER; $i++) {
            $store->create(self::record('s' . $i, 'ada', time() + 3600));
        }

        self::assertNull($store->read(new ZitadelSessionId('s0')));
        for ($i = 1; $i <= self::PER_USER; $i++) {
            self::assertNotNull($store->read(new ZitadelSessionId('s' . $i)));
        }
    }

    public function testCreateIsRefusedAtTheTotalLimitAndKeepsTheLiveRecords(): void
    {
        $store = new ZitadelMemoryStore();
        for ($i = 0; $i < self::LIVE_RECORDS; $i++) {
            $store->create(self::record('s' . $i, 'user' . $i, time() + 3600));
        }

        $this->expectException(ZitadelStoreUnavailableException::class);
        try {
            $store->create(self::record('overflow', 'extra', time() + 3600));
        } finally {
            $missing = [];
            for ($i = 0; $i < self::LIVE_RECORDS; $i++) {
                if ($store->read(new ZitadelSessionId('s' . $i)) === null) {
                    $missing[] = $i;
                }
            }
            self::assertSame([], $missing);
        }
    }

    private static function record(string $id, string $user, int $expiresAt): ZitadelUserSessionRecord
    {
        return new ZitadelUserSessionRecord(
            id: new ZitadelSessionId($id),
            userId: new ZitadelUserId($user),
            data: 'sealed',
            expiresAt: $expiresAt,
        );
    }
}
