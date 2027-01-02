<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Session;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Session\ZitadelMemoryStore;
use Zitadel\Auth\Session\ZitadelUserSessionRecord;

final class ZitadelMemoryStoreTest extends TestCase
{
    private const int TOTAL_RECORDS = 100000;

    private const int PER_USER = 100;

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

    public function testOldestRecordOverallIsDroppedAtTheTotalLimit(): void
    {
        ini_set('memory_limit', '512M');
        $store = new ZitadelMemoryStore();
        for ($i = 0; $i < self::TOTAL_RECORDS; $i++) {
            $store->create(self::record('s' . $i, 'user' . $i, time() + 3600));
        }

        $store->create(self::record('newest', 'extra', time() + 3600));

        self::assertNull($store->read(new ZitadelSessionId('s0')));
        self::assertNotNull($store->read(new ZitadelSessionId('newest')));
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
