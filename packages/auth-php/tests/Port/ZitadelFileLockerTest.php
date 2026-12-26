<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Port;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;
use Zitadel\Auth\Failure\ZitadelTryAgainException;
use Zitadel\Auth\Port\ZitadelFileLocker;

final class ZitadelFileLockerTest extends TestCase
{
    public function testReturnsTheResultAndReleasesTheLock(): void
    {
        $locker = new ZitadelFileLocker();

        self::assertSame(1, $locker->withLock('release', 5, 0, static fn(): int => 1));
        self::assertSame(2, $locker->withLock('release', 5, 0, static fn(): int => 2));
    }

    public function testReleasesTheLockWhenTheJobFails(): void
    {
        $locker = new ZitadelFileLocker();
        $fail = static function (): never {
            throw new \DomainException();
        };
        try {
            $locker->withLock('failing', 5, 0, $fail);
        } catch (\Throwable) {
        }

        self::assertSame(3, $locker->withLock('failing', 5, 0, static fn(): int => 3));
    }

    public function testGivesUpWhenAnotherHoldsTheKey(): void
    {
        $locker = new ZitadelFileLocker();
        $this->expectException(ZitadelTryAgainException::class);

        $locker->withLock('busy', 5, 0, static fn(): bool => $locker->withLock('busy', 5, 0, static fn(): bool => true));
    }

    public function testReportsAnUnusableDirectory(): void
    {
        $this->expectException(ZitadelStoreUnavailableException::class);

        new ZitadelFileLocker('/nonexistent/zitadel')->withLock('a', 5, 0, static fn(): bool => true);
    }
}
