<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel\Tests\Port;

use Illuminate\Cache\ArrayStore;
use Illuminate\Cache\Repository;
use Illuminate\Contracts\Cache\Lock;
use Illuminate\Contracts\Cache\Store;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;
use Zitadel\Auth\Failure\ZitadelTryAgainException;
use Zitadel\Auth\Laravel\Port\ZitadelLaravelLocker;
use Zitadel\Auth\Port\ZitadelLockerInterface;
use Zitadel\Auth\Testkit\ZitadelLockerContract;

final class ZitadelLaravelLockerTest extends ZitadelLockerContract
{
    #[\Override]
    protected function createLocker(): ZitadelLockerInterface
    {
        return new ZitadelLaravelLocker(new Repository(new ArrayStore()));
    }

    public function testAsksToTryAgainWhileAnotherHoldsTheKey(): void
    {
        $locker = $this->createLocker();

        $this->expectException(ZitadelTryAgainException::class);
        $locker->withLock('key', 60, 0, static fn(): mixed => $locker->withLock('key', 60, 0, static fn(): int => 1));
    }

    public function testRefusesACacheWithoutLocks(): void
    {
        $locker = new ZitadelLaravelLocker(new Repository(self::createStub(Store::class)));

        $this->expectException(ZitadelConfigInvalidException::class);
        $locker->withLock('key', 1, 0, static fn(): int => 1);
    }

    public function testKeepsTheResultWhenTheLockCannotBeReleased(): void
    {
        $lock = self::createStub(Lock::class);
        $lock->method('release')->willThrowException(new \RuntimeException('down'));
        $store = new class ($lock) extends ArrayStore {
            public function __construct(private readonly Lock $broken)
            {
                parent::__construct();
            }

            #[\Override]
            public function lock($name, $seconds = 0, $owner = null): Lock
            {
                return $this->broken;
            }
        };

        self::assertSame(1, new ZitadelLaravelLocker(new Repository($store))->withLock('key', 1, 0, static fn(): int => 1));
    }

    public function testReportsAFailedStoreAsAStoreFailure(): void
    {
        $store = new class extends ArrayStore {
            #[\Override]
            public function lock($name, $seconds = 0, $owner = null): never
            {
                throw new \RuntimeException('down');
            }
        };

        $this->expectException(ZitadelStoreUnavailableException::class);
        new ZitadelLaravelLocker(new Repository($store))->withLock('key', 1, 0, static fn(): int => 1);
    }
}
