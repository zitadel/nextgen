<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Jose;

use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Identifier\ZitadelKeyId;
use Zitadel\Auth\Jose\ZitadelKeySet;
use Zitadel\Auth\Metadata\ZitadelDiscovery;
use Zitadel\Auth\Tests\AuthTestCase;

final class ZitadelKeySetTest extends AuthTestCase
{
    public function testLoadsOnceAndLimitsTheReloadForUnknownKeys(): void
    {
        $keys = new ZitadelKeySet(new ZitadelDiscovery($this->issuer->issuer, $this->http(), $this->cache), $this->http(), $this->cache);
        $keys->key(new ZitadelKeyId('fake-1'));
        $keys->key(null);
        self::assertCount(2, $this->issuer->requests);

        for ($i = 0; $i < 5; $i++) {
            try {
                $keys->key(new ZitadelKeyId('forged'));
                self::fail('An unknown key was found.');
            } catch (ZitadelTokenInvalidException) {
            }
        }

        self::assertCount(3, $this->issuer->requests);
    }

    public function testFetchesAnUnknownKeyAfterALoadFromASharedCache(): void
    {
        $discovery = new ZitadelDiscovery($this->issuer->issuer, $this->http(), $this->cache);
        new ZitadelKeySet($discovery, $this->http(), $this->cache)->key(new ZitadelKeyId('fake-1'));
        $other = new ZitadelKeySet($discovery, $this->http(), $this->cache);
        $other->key(new ZitadelKeyId('fake-1'));
        $calls = count($this->issuer->requests);

        try {
            $other->key(new ZitadelKeyId('new'));
            self::fail('An unknown key was found.');
        } catch (ZitadelTokenInvalidException) {
        }

        self::assertCount($calls + 1, $this->issuer->requests);
    }

    public function testUsesGivenKeysAndNeverFetchesThem(): void
    {
        $given = $this->issuer->signer->publicKey();
        $discovery = new ZitadelDiscovery($this->issuer->issuer, $this->http(), $this->cache);
        $keys = new ZitadelKeySet($discovery, $this->http(), $this->cache, [], [$given]);

        self::assertSame($given, $keys->key($given->keyId));
        self::assertSame($given, $keys->key(null));
        self::assertSame([], $this->issuer->requests);

        $this->expectException(ZitadelTokenInvalidException::class);
        $keys->key(new ZitadelKeyId('other'));
    }

    public function testCountsEachLookupInTheCache(): void
    {
        $keys = $this->auth()->keys;
        $id = $this->issuer->signer->publicKey()->keyId;
        $counts = $this->lookups(static function () use ($keys, $id): void {
            $keys->key($id);
            $keys->key($id);
        });

        self::assertSame(1, $counts['keys:miss'] ?? null);
        self::assertSame(1, $counts['keys:hit'] ?? null);
    }
}
