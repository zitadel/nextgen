<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests;

use Zitadel\Auth\Credential\ZitadelPublicCredential;
use Zitadel\Auth\Dialect\ZitadelV5Dialect;
use Zitadel\Auth\Grant\ZitadelTokenClient;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Port\ZitadelFileLocker;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

final class PartsTest extends AuthTestCase
{
    public function testFillsEveryPartWithADefault(): void
    {
        $auth = new ZitadelAuth($this->issuer->config(), $this->http(), $this->cache);

        self::assertSame($this->cache, $auth->services->cache);
        self::assertInstanceOf(ZitadelFileLocker::class, $auth->services->locker);
        self::assertInstanceOf(ZitadelPublicCredential::class, $auth->credential);
        self::assertInstanceOf(ZitadelV5Dialect::class, $auth->options->dialect);
    }

    public function testUsesThePartThatAnOptionNames(): void
    {
        $credential = new ZitadelPublicCredential(new ZitadelClientId('other'));
        $auth = new ZitadelAuth($this->issuer->config(), $this->http(), $this->cache, new ZitadelAuthOptions(credential: $credential));

        self::assertSame($credential, $auth->credential);
    }

    public function testTheConfigurationIsTheOneGiven(): void
    {
        self::assertSame($this->issuer->issuer->value, (new ZitadelAuth($this->issuer->config(), $this->http(), $this->cache))->config->issuer->value);
    }

    public function testTheCacheIsTheOneGiven(): void
    {
        self::assertSame($this->cache, (new ZitadelAuth($this->issuer->config(), $this->http(), $this->cache))->cache());
    }

    public function testTheClockIsTheOneGiven(): void
    {
        $options = new ZitadelAuthOptions(clock: $this->clock);

        self::assertSame($this->clock, (new ZitadelAuth($this->issuer->config(), $this->http(), $this->cache, $options))->clock());
    }

    public function testNoPostOfACallersOwnForm(): void
    {
        self::assertNotContains('post', get_class_methods(ZitadelTokenClient::class));
    }

    public function testNoSessionSourceByDefault(): void
    {
        self::assertNull(new ZitadelAuthOptions()->sessionSource);
    }

    public function testTheStandardAlgorithms(): void
    {
        self::assertSame([], new ZitadelAuthOptions()->algorithms);
    }

    public function testMfa(): void
    {
        self::assertSame(['mfa'], new ZitadelAuthOptions()->mfaAcrValues);
    }
}
