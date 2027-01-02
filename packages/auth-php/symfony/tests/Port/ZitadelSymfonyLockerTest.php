<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Tests\Port;

use Symfony\Component\Lock\LockFactory;
use Symfony\Component\Lock\Store\InMemoryStore;
use Zitadel\Auth\Failure\ZitadelTryAgainException;
use Zitadel\Auth\Port\ZitadelFileLocker;
use Zitadel\Auth\Port\ZitadelLockerInterface;
use Zitadel\Auth\Symfony\Port\ZitadelSymfonyLocker;
use Zitadel\Auth\Testkit\ZitadelLockerContract;

final class ZitadelSymfonyLockerTest extends ZitadelLockerContract
{
    #[\Override]
    protected function createLocker(): ZitadelLockerInterface
    {
        return new ZitadelSymfonyLocker(new LockFactory(new InMemoryStore()));
    }

    public function testGivesUpAfterTheWait(): void
    {
        $locks = new LockFactory(new InMemoryStore());
        $held = $locks->createLock('zitadel:lock:key');
        self::assertTrue($held->acquire());
        $this->expectException(ZitadelTryAgainException::class);

        new ZitadelSymfonyLocker($locks)->withLock('key', 5, 0, static fn(): int => 1);
    }

    public function testUsesFilesWithoutLocksOfTheApplication(): void
    {
        self::assertInstanceOf(ZitadelFileLocker::class, ZitadelSymfonyLocker::create(null));
    }
}
