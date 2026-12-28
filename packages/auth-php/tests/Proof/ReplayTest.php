<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Proof;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelProofLimitReachedException;
use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Port\ZitadelQuota;
use Zitadel\Auth\Proof\ZitadelReplayGuard;

final class ReplayTest extends TestCase
{
    #[DataProvider('replayGuardCases')]
    public function testReplayGuard(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function replayGuardCases(): iterable
    {
        yield 'the first use' => [static function (): void {
            $guard = new ZitadelReplayGuard(new ZitadelMemoryCache(2));
            self::assertTrue($guard->first('jti', 'a', 60));
        }];
        yield 'a second use' => [static function (): void {
            $guard = new ZitadelReplayGuard(new ZitadelMemoryCache(2));
            $guard->first('jti', 'a', 60);
            self::assertFalse($guard->first('jti', 'a', 60));
        }];
        yield 'another kind is another value' => [static function (): void {
            $guard = new ZitadelReplayGuard(new ZitadelMemoryCache(2));
            $guard->first('jti', 'a', 60);
            self::assertTrue($guard->first('other', 'a', 60));
        }];
        yield 'a full cache fails closed' => [static function (self $t): void {
            $guard = new ZitadelReplayGuard(new ZitadelMemoryCache(2));
            $guard->first('jti', 'a', 60);
            $guard->first('other', 'a', 60);
            $t->expectException(ZitadelStoreUnavailableException::class);
            $guard->first('jti', 'b', 60);
        }];
    }

    public function testReplayGuardRefusesANewValueOfAnOwnerAtTheLimit(): void
    {
        $guard = new ZitadelReplayGuard(new ZitadelMemoryCache());
        $quota = new ZitadelQuota('alice', 1);
        self::assertTrue($guard->first('jti', 'a', 60, $quota));

        try {
            $guard->first('jti', 'b', 60, $quota);
            self::fail('A value over the limit passed.');
        } catch (ZitadelProofLimitReachedException $e) {
            self::assertSame(429, $e->errorCode->httpStatus());
        }
        self::assertFalse($guard->first('jti', 'a', 60, $quota));
    }

    public function testReplayGuardFailsClosedOnAnAnswerThatItDoesNotKnow(): void
    {
        $cache = self::createStub(ZitadelCacheInterface::class);
        $cache->method('addWithinLimit')->willReturnCallback(static fn(): mixed => true);
        $this->expectException(ZitadelStoreUnavailableException::class);

        new ZitadelReplayGuard($cache)->first('jti', 'a', 60, new ZitadelQuota('alice', 1));
    }
}
