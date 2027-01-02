<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Jose;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\Attributes\TestWith;
use Psr\Http\Message\RequestInterface;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Identifier\ZitadelKeyId;
use Zitadel\Auth\Jose\ZitadelKeySet;
use Zitadel\Auth\Jose\ZitadelPemSigner;
use Zitadel\Auth\Jose\ZitadelPublicKey;
use Zitadel\Auth\Jose\ZitadelStandardAlgorithms;
use Zitadel\Auth\Metadata\ZitadelDiscovery;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Testkit\ZitadelScriptedTransport;
use Zitadel\Auth\Tests\AuthTestCase;

final class KeysetTest extends AuthTestCase
{
    /** @param \Closure(self): void $case */
    #[DataProvider('keySetCachesAndLimitsRequestsCases')]
    public function testKeySetCachesAndLimitsRequests(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function keySetCachesAndLimitsRequestsCases(): iterable
    {
        yield 'asks once' => [static function (self $t): void {
            $keys = $t->keys();
            $id = $t->issuer->signer->publicKey()->keyId;
            $t->issuer->answer('/keys', ['keys' => [$t->issuer->signer->publicKey()->toJwk(), ['kty' => 'new']]]);
            $counts = $t->lookups(static function () use ($keys, $id): void {
                $keys->key($id);
                $keys->key($id);
                $keys->key(null);
            });

            self::assertSame(1, $counts['keys:miss'] ?? null);
            self::assertSame(2, $counts['keys:hit'] ?? null);
        }];
        yield 'limits the requests for unknown keys' => [static function (self $t): void {
            $keys = $t->keys();
            $id = $t->issuer->signer->publicKey()->keyId;
            $t->issuer->answer('/keys', ['keys' => [$t->issuer->signer->publicKey()->toJwk(), ['kty' => 'new']]]);
            $keys->key($id);
            for ($i = 0; $i < 3; $i++) {
                try {
                    $keys->key(new ZitadelKeyId('unknown'));
                    self::fail('An unknown key was found.');
                } catch (ZitadelTokenInvalidException) {
                }
            }

            self::assertLessThanOrEqual(2, $t->fetches());
        }];
        yield 'asks again after ten minutes' => [static function (self $t): void {
            $keys = $t->keys();
            $id = $t->issuer->signer->publicKey()->keyId;
            $t->issuer->answer('/keys', ['keys' => [$t->issuer->signer->publicKey()->toJwk(), ['kty' => 'new']]]);
            $keys->key($id);
            $t->clock->advance(660);
            $before = $t->fetches();
            $keys->key($id);

            self::assertSame($before + 1, $t->fetches());
        }];
        yield 'keeps the cached key when a fetch fails' => [static function (self $t): void {
            $keys = $t->keys();
            $id = $t->issuer->signer->publicKey()->keyId;
            $t->issuer->answer('/keys', ['keys' => [$t->issuer->signer->publicKey()->toJwk(), ['kty' => 'new']]]);
            $keys->key($id);
            $t->clock->advance(660);
            $t->issuer->answer('/keys', [], 500);

            self::assertSame($id?->value, $keys->key($id)->keyId?->value);
        }];
        yield 'a failed fetch keeps the limit and says so' => [static function (self $t): void {
            $keys = $t->keys();
            $id = $t->issuer->signer->publicKey()->keyId;
            $t->issuer->answer('/keys', ['keys' => [$t->issuer->signer->publicKey()->toJwk()]]);
            $keys->key($id);
            $t->issuer->answer('/keys', [], 404);
            $before = $t->fetches();
            for ($i = 0; $i < 3; $i++) {
                try {
                    $keys->key(new ZitadelKeyId('unknown'));
                    self::fail('An unknown key was found.');
                } catch (ZitadelServerUnavailableException) {
                }
            }

            self::assertSame($before + 1, $t->fetches());
        }];
        yield 'a failed refresh is tried again after 30 seconds' => [static function (self $t): void {
            $keys = $t->keys();
            $id = $t->issuer->signer->publicKey()->keyId;
            $t->issuer->answer('/keys', ['keys' => [$t->issuer->signer->publicKey()->toJwk()]]);
            $keys->key($id);
            $t->clock->advance(660);
            $t->issuer->answer('/keys', [], 500);
            $keys->key($id);
            $before = $t->fetches();
            $keys->key($id);
            self::assertSame($before, $t->fetches());
            $t->clock->advance(31);
            $keys->key($id);
            self::assertSame($before + 1, $t->fetches());
        }];
        yield 'gives every key that fits' => [static function (self $t): void {
            $jwk = $t->issuer->signer->publicKey()->toJwk();
            unset($jwk['kid']);
            $other = [...$jwk, 'use' => 'other'];
            $t->issuer->answer('/keys', ['keys' => [$jwk, $other, [...$jwk, 'use' => 'enc']]]);

            self::assertCount(2, $t->keys()->keys(null, 'ES256'));
        }];
        yield 'an RSA key without an algorithm signs RS256 only' => [static function (self $t): void {
            $key = openssl_pkey_new(['private_key_type' => OPENSSL_KEYTYPE_RSA, 'private_key_bits' => 2048]);
            self::assertNotFalse($key);
            $details = openssl_pkey_get_details($key);
            self::assertIsArray($details);
            $rsa = $details['rsa'] ?? null;
            self::assertIsArray($rsa);
            $encode = static fn(mixed $b): string => is_string($b) ? rtrim(strtr(base64_encode($b), '+/', '-_'), '=') : '';
            $t->issuer->answer('/keys', ['keys' => [['kty' => 'RSA', 'n' => $encode($rsa['n'] ?? null), 'e' => $encode($rsa['e'] ?? null)]]]);

            self::assertCount(1, $t->keys()->keys(null, 'RS256'));
            $t->expectException(ZitadelTokenInvalidException::class);
            $t->keys()->keys(null, 'PS256');
        }];
        yield 'refuses a key that the server withdrew' => [static function (self $t): void {
            $keys = $t->keys();
            $id = $t->issuer->signer->publicKey()->keyId;
            $t->issuer->answer('/keys', ['keys' => [$t->issuer->signer->publicKey()->toJwk(), ['kty' => 'new']]]);
            $keys->key($id);
            $t->clock->advance(660);
            $t->serve('other');
            $t->expectException(ZitadelTokenInvalidException::class);
            $keys->key($id);
        }];
    }

    #[TestWith([599, 1], 'a known key is not read again before ten minutes')]
    #[TestWith([601, 2], 'a known key is read again after ten minutes')]
    public function testAKnownKeyIsReadAgainAfterTenMinutes(int $seconds, int $reads): void
    {
        $keys = $this->keys();
        $id = $this->issuer->signer->publicKey()->keyId;
        $keys->key($id);
        $this->clock->advance($seconds);
        $keys->key($id);

        self::assertSame($reads, $this->fetches());
    }

    public function testAnUnreachableServerIsUnavailable(): void
    {
        $transport = new ZitadelScriptedTransport($this->issuer);
        $http = ZitadelHttpClient::from($transport, $this->factory);
        $discovery = new ZitadelDiscovery($this->issuer->issuer, $http, $this->cache, clock: $this->clock);
        $discovery->metadata();
        $transport->failNext(1);
        $this->expectException(ZitadelServerUnavailableException::class);

        (new ZitadelKeySet($discovery, $http, $this->cache))->keys(null);
    }

    public function testANullKeyEntryIsSkipped(): void
    {
        $this->issuer->answer('/keys', ['keys' => [null, $this->issuer->signer->publicKey()->toJwk()]]);

        self::assertCount(1, $this->keys()->keys(null));
    }

    public function testAFirstLoadThatFailsIsAskedAgainAtOnce(): void
    {
        $keys = $this->keys();
        $this->issuer->answer('/keys', [], 500);
        try {
            $keys->keys(null);
            self::fail('A key was found.');
        } catch (ZitadelServerUnavailableException) {
        }
        $this->issuer->answer('/keys', ['keys' => [$this->issuer->signer->publicKey()->toJwk()]]);

        self::assertCount(1, $keys->keys(null));
    }

    public function testKeySetUnavailable(): void
    {
        $this->issuer->answer('/keys', [], 500);
        $this->expectException(ZitadelServerUnavailableException::class);

        $this->keys()->key(new ZitadelKeyId('k'));
    }

    public function testAKeyWithoutAKeyIdIsTriedForATokenWithOne(): void
    {
        $jwk = $this->issuer->signer->publicKey()->toJwk();
        unset($jwk['kid']);
        $this->issuer->answer('/keys', ['keys' => [$jwk]]);

        self::assertCount(1, $this->keys()->keys(new ZitadelKeyId('a')));
    }

    public function testAnUnknownKeyIdIsAskedForAlsoWhenAKeyWithoutOneMatches(): void
    {
        $jwk = $this->issuer->signer->publicKey()->toJwk();
        unset($jwk['kid']);
        $this->issuer->answer('/keys', ['keys' => [$jwk]]);
        $keys = $this->keys();
        $keys->keys(new ZitadelKeyId('a'));

        $keys->keys(new ZitadelKeyId('b'));

        self::assertSame(2, $this->fetches());
    }

    /**
     * @return iterable<string, array{array<string, mixed>}>
     */
    public static function unusableBodies(): iterable
    {
        yield 'no keys' => [['keys' => []]];
        yield 'an empty object' => [[]];
        yield 'only keys that are skipped' => [['keys' => [['kty' => 'EC', 'use' => 'enc'], ['kty' => 'new']]]];
        yield 'only a key that must not verify' => [['keys' => [['kty' => 'EC', 'crv' => 'P-256', 'key_ops' => ['sign']]]]];
    }

    /** @param array<string, mixed> $body */
    #[DataProvider('unusableBodies')]
    public function testAnAnswerWithoutAUsableKeyKeepsTheKeys(array $body): void
    {
        $keys = $this->keys();
        $id = $this->issuer->signer->publicKey()->keyId;
        $keys->keys($id);
        $key = 'zitadel:keys:' . $this->issuer->issuer->value . '/keys';
        $stored = $this->cache->get($key);
        $this->issuer->answer('/keys', $body);
        for ($i = 0; $i < 2; $i++) {
            try {
                $keys->key(new ZitadelKeyId('new'));
                self::fail('An unknown key was found.');
            } catch (ZitadelServerUnavailableException) {
            }
        }
        $this->clock->advance(660);

        self::assertSame($id?->value, $keys->key($id)->keyId?->value);
        self::assertSame($stored, $this->cache->get($key));
    }

    /** @param array<string, mixed> $body */
    #[DataProvider('unusableBodies')]
    public function testAFirstLoadWithoutAUsableKeyCachesNothing(array $body): void
    {
        $this->issuer->answer('/keys', $body);
        try {
            $this->keys()->key(null);
            self::fail('A key was found.');
        } catch (ZitadelServerUnavailableException) {
        }

        self::assertNull($this->cache->get('zitadel:keys:' . $this->issuer->issuer->value . '/keys'));
    }

    /** @param array<string, mixed> $body */
    #[DataProvider('unusableBodies')]
    public function testACachedBodyWithoutAUsableKeyIsNotUsed(array $body): void
    {
        $this->cache->put('zitadel:keys:' . $this->issuer->issuer->value . '/keys', json_encode($body, JSON_THROW_ON_ERROR), 60);

        $this->keys()->key(null);

        self::assertSame(1, $this->fetches());
    }

    public function testASetWithoutKeysIsUnavailable(): void
    {
        $this->issuer->answer('/keys', ['keys' => []]);
        $this->expectException(ZitadelServerUnavailableException::class);

        $this->keys()->key(new ZitadelKeyId('k'));
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('fixedKeySetCases')]
    public function testFixedKeySet(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function fixedKeySetCases(): iterable
    {
        yield 'gives the key without a request' => [static function (self $t): void {
            $given = $t->issuer->signer->publicKey();
            $discovery = new ZitadelDiscovery($t->issuer->issuer, $t->http(), $t->cache, clock: $t->clock);
            $keys = new ZitadelKeySet($discovery, $t->http(), $t->cache, [], [$given]);

            self::assertSame($given, $keys->key($given->keyId));
            self::assertSame($given, $keys->key(null));
            self::assertSame([], $t->issuer->requests);
        }];
        yield 'the key verifies its algorithm only' => [static function (self $t): void {
            $given = $t->issuer->signer->publicKey();

            self::assertFalse(ZitadelStandardAlgorithms::named('RS256')?->verify($given, 'd', $t->issuer->signer->sign('d')));
        }];
        yield 'refuses another key' => [static function (self $t): void {
            $given = $t->issuer->signer->publicKey();
            $discovery = new ZitadelDiscovery($t->issuer->issuer, $t->http(), $t->cache, clock: $t->clock);
            $keys = new ZitadelKeySet($discovery, $t->http(), $t->cache, [], [$given]);

            $t->expectException(ZitadelTokenInvalidException::class);
            $keys->key(new ZitadelKeyId('other'));
        }];
    }

    public function testKeySetLoad(): void
    {
        $this->issuer->answer('/.well-known/openid-configuration', [], 503);
        $this->expectException(ZitadelServerUnavailableException::class);

        $this->keys()->key(null);
    }

    /**
     * A process that starts with the keys of the shared cache still fetches when a token names a new key.
     *
     * @param list<string> $asked
     */
    #[DataProvider('rotations')]
    public function testKeySetFetchesARotatedKeyAfterTheSharedCache(array $asked): void
    {
        $this->serve('old');
        $this->keys()->key(new ZitadelKeyId('old'));
        $this->serve('new');
        $keys = $this->keys();
        foreach ($asked as $id) {
            self::assertSame($id, $keys->key(new ZitadelKeyId($id))->keyId?->value);
        }
    }

    /** @return iterable<string, array{list<string>}> */
    public static function rotations(): iterable
    {
        yield 'the new key first' => [['new']];
        yield 'a cached key first' => [['old', 'new']];
    }

    public function testAFailingCacheCountsAsEmptyAndTakesNothing(): void
    {
        $cache = self::createStub(ZitadelCacheInterface::class);
        $cache->method('get')->willThrowException(new \RuntimeException('down'));
        $cache->method('put')->willThrowException(new \RuntimeException('down'));
        $cache->method('addIfAbsent')->willThrowException(new \RuntimeException('down'));
        $keys = new ZitadelKeySet(new ZitadelDiscovery($this->issuer->issuer, $this->http(), $cache), $this->http(), $cache);
        $id = $this->issuer->signer->publicKey()->keyId;

        self::assertSame($id?->value, $keys->key($id)->keyId?->value);
    }

    public function testAKeyWhoseKeyOpsLacksVerifyIsSkipped(): void
    {
        $jwk = $this->issuer->signer->publicKey()->toJwk();
        unset($jwk['key_ops']);
        $this->issuer->answer('/keys', ['keys' => [
            [...$jwk, 'kid' => 'no', 'key_ops' => ['sign']],
            [...$jwk, 'kid' => 'yes', 'key_ops' => ['verify']],
            [...$jwk, 'kid' => 'plain'],
        ]]);

        $ids = array_map(static fn(ZitadelPublicKey $key): ?string => $key->keyId?->value, $this->keys()->keys(null));

        self::assertSame(['yes', 'plain'], $ids);
    }

    public function testKeysAreUsedFor24HoursAfterTheirFetch(): void
    {
        $id = $this->issuer->signer->publicKey()->keyId;
        $this->keys()->keys($id);
        $this->issuer->answer('/keys', [], 500);
        $this->clock->advance(86_399);

        self::assertSame($id?->value, $this->keys()->key($id)->keyId?->value);
        $this->clock->advance(2);
        $this->expectException(ZitadelServerUnavailableException::class);
        $this->keys()->key($id);
    }

    public function testAChangedKeysAddressKeepsTheOldKeysUntilTheNewOneServes(): void
    {
        $id = $this->issuer->signer->publicKey()->keyId;
        $this->keys()->keys($id);
        $base = $this->issuer->issuer->value;
        $this->issuer->answer('/.well-known/openid-configuration', [
            'issuer' => $base,
            'token_endpoint' => $base . '/token',
            'jwks_uri' => $base . '/moved',
        ]);
        $this->issuer->answer('/moved', [], 500);
        $this->clock->advance(3601);
        $keys = $this->keys();

        self::assertSame($id?->value, $keys->key($id)->keyId?->value);
        try {
            $keys->key(new ZitadelKeyId('b'));
            self::fail('An unknown key was found.');
        } catch (ZitadelServerUnavailableException) {
        }

        $jwk = $this->issuer->signer->publicKey()->toJwk();
        $this->issuer->answer('/moved', ['keys' => [[...$jwk, 'kid' => 'b']]]);
        $this->clock->advance(31);

        self::assertSame('b', $keys->key(new ZitadelKeyId('b'))->keyId?->value);
        $this->expectException(ZitadelTokenInvalidException::class);
        $keys->key($id);
    }

    private function serve(string $id): void
    {
        $key = openssl_pkey_new(['private_key_type' => OPENSSL_KEYTYPE_EC, 'curve_name' => 'prime256v1']);
        self::assertNotFalse($key);
        openssl_pkey_export($key, $pem);
        self::assertIsString($pem);
        $signer = new ZitadelPemSigner(new ZitadelSecret($pem), 'ES256', new ZitadelKeyId($id));
        $this->issuer->answer('/keys', ['keys' => [$signer->publicKey()->toJwk()]]);
    }

    private function keys(): ZitadelKeySet
    {
        return new ZitadelKeySet(new ZitadelDiscovery($this->issuer->issuer, $this->http(), $this->cache, clock: $this->clock), $this->http(), $this->cache);
    }

    private function fetches(): int
    {
        return count(array_filter($this->issuer->requests, static fn(RequestInterface $r): bool => $r->getUri()->getPath() === '/keys'));
    }
}
