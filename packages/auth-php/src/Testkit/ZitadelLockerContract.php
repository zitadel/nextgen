<?php

declare(strict_types=1);

namespace Zitadel\Auth\Testkit;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Port\ZitadelLockerInterface;

/**
 * The rules of a locker.
 *
 * Extend this class and return your implementation from the factory.
 */
abstract class ZitadelLockerContract extends TestCase
{
    abstract protected function createLocker(): ZitadelLockerInterface;

    public function testGivesBackTheResultOfTheJob(): void
    {
        self::assertSame(7, $this->createLocker()->withLock('key', 5, 1, static fn(): int => 7));
    }

    public function testReleasesTheKeyAfterAFailedJob(): void
    {
        $locker = $this->createLocker();
        try {
            $locker->withLock('key', 60, 1, static fn(): \DateInterval => new \DateInterval('failing'));
            self::fail('The exception of the job was lost.');
        } catch (\Exception) {
        }

        self::assertSame('again', $locker->withLock('key', 60, 0, static fn(): string => 'again'));
    }
}
