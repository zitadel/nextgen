<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests;

use PHPUnit\Framework\Attributes\DataProvider;
use Zitadel\Auth\Credential\ZitadelPublicCredential;
use Zitadel\Auth\Dialect\ZitadelV4Dialect;
use Zitadel\Auth\Port\ZitadelFileLocker;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

final class PartsTest extends AuthTestCase
{
    /** @param \Closure(self): void $case */
    #[DataProvider('defaults')]
    public function testPartsHaveDefaultsAndADecoratorSeesThem(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function defaults(): iterable
    {
        yield 'the configuration' => [static function (self $t): void {
            self::assertSame($t->issuer->issuer->value, (new ZitadelAuth($t->issuer->config(), $t->http(), $t->cache))->config->issuer->value);
        }];
        yield 'the cache' => [static function (self $t): void {
            self::assertSame($t->cache, (new ZitadelAuth($t->issuer->config(), $t->http(), $t->cache))->services->cache);
        }];
        yield 'the locker' => [static function (self $t): void {
            self::assertInstanceOf(ZitadelFileLocker::class, (new ZitadelAuth($t->issuer->config(), $t->http(), $t->cache))->services->locker);
        }];
        yield 'the credential' => [static function (self $t): void {
            self::assertInstanceOf(ZitadelPublicCredential::class, (new ZitadelAuth($t->issuer->config(), $t->http(), $t->cache))->credential);
        }];
        yield 'the dialect' => [static function (self $t): void {
            self::assertInstanceOf(ZitadelV4Dialect::class, (new ZitadelAuth($t->issuer->config(), $t->http(), $t->cache))->options->dialect);
        }];
        yield 'no session source' => [static function (self $t): void {
            self::assertNull(new ZitadelAuthOptions()->sessionSource);
        }];
        yield 'the standard algorithms' => [static function (self $t): void {
            // An empty list means the standard algorithms.
            self::assertSame([], new ZitadelAuthOptions()->algorithms);
        }];
        yield 'mfa' => [static function (self $t): void {
            self::assertSame(['mfa'], new ZitadelAuthOptions()->mfaAcrValues);
        }];
    }
}
