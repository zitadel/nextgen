<?php

declare(strict_types=1);

namespace Zitadel\Auth\Jose;

use Psr\Http\Message\RequestInterface;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Identifier\ZitadelKeyId;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Internal\LenientCache;
use Zitadel\Auth\Internal\Telemetry;
use Zitadel\Auth\Internal\Transport;
use Zitadel\Auth\Metadata\ZitadelDiscovery;
use Zitadel\Auth\Metadata\ZitadelServerMetadata;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Telemetry\ZitadelAttributes;

/**
 * The signing keys of the login server (`jwks_uri`), cached.
 *
 * An unknown key ID loads the keys again, at most once in 30 seconds, so a forged key ID cannot
 * flood the server.
 */
final readonly class ZitadelKeySet
{
    private const int LIFE_SECONDS = 86_400;
    /** Cached keys are fetched again after this time, also when the key is among them. */
    private const int STALE_SECONDS = 600;
    private const int REFRESH_SECONDS = 30;

    private readonly LenientCache $cache;

    /**
     * @param list<string> $allowedPrivateHosts hosts that can have a private address
     * @param list<ZitadelPublicKey> $fixed keys given by hand; then `jwks_uri` is never read
     */
    public function __construct(
        private ZitadelDiscovery $discovery,
        private ZitadelHttpClient $http,
        ZitadelCacheInterface $cache,
        private array $allowedPrivateHosts = [],
        private array $fixed = [],
    ) {
        $this->cache = new LenientCache($cache);
    }

    /**
     * The first key that fits.
     *
     * @throws ZitadelTokenInvalidException when the server has no such key
     * @throws ZitadelServerUnavailableException when the keys cannot be fetched
     */
    public function key(?ZitadelKeyId $keyId): ZitadelPublicKey
    {
        return $this->keys($keyId)[0];
    }

    /**
     * Every key that fits the key ID and the algorithm of a token. The token is good when one of
     * them verifies it.
     *
     * @return non-empty-list<ZitadelPublicKey>
     * @throws ZitadelTokenInvalidException when the server has no such key
     * @throws ZitadelServerUnavailableException when the keys cannot be fetched
     */
    public function keys(?ZitadelKeyId $keyId, ?string $algorithm = null): array
    {
        if ($this->fixed !== []) {
            return $this->given($keyId, $algorithm);
        }
        $metadata = $this->discovery->metadata();
        $address = $metadata->endpoint('jwks_uri');
        $key = 'zitadel:keys:' . $address->toString();
        // The keys of an old address stay in use until the new one has returned a usable set.
        $cached = $this->stored($key) ?? $this->stored(self::latest($metadata));
        $found = $cached === null ? [] : self::find($cached, $keyId, $algorithm);
        $known = $keyId === null || ($cached !== null && self::names($cached, $keyId));
        Telemetry::lookup('keys', $found !== [] && $known);
        if ($found !== [] && $known) {
            if (!$this->cache->addIfAbsent($key . ':fresh', self::STALE_SECONDS)) {
                return $found;
            }
            try {
                $body = $this->load($metadata, $address, $key, 'refresh');
            } catch (ZitadelAuthException) {
                // The cached key still works, so an outage does not stop requests.
                return $found;
            }

            return self::usable(self::find($body, $keyId, $algorithm));
        }
        if ($cached !== null && !$this->cache->addIfAbsent($key . ':refresh', self::REFRESH_SECONDS)) {
            // The key can be a new one that the failed fetch would have brought.
            if (!$known && $this->cache->get($key . ':failed') === '1') {
                throw new ZitadelServerUnavailableException('The signing keys cannot be read.');
            }

            return self::usable($found);
        }
        $body = $this->load($metadata, $address, $key, $cached === null ? 'start' : 'unknown_key');

        return self::usable(self::find($body, $keyId, $algorithm));
    }

    private function load(
        ZitadelServerMetadata $metadata,
        \Uri\Rfc3986\Uri $address,
        string $key,
        string $reason,
    ): string {
        Telemetry::count(ZitadelAttributes::METRIC_KEY_FETCHES, [ZitadelAttributes::KEYS_REASON => $reason]);
        // Set before the fetch, so that others do not call a new key invalid meanwhile.
        $this->cache->put($key . ':failed', '1', self::REFRESH_SECONDS);
        try {
            $body = Telemetry::span(
                ZitadelAttributes::SPAN_KEYS_FETCH,
                [ZitadelAttributes::KEYS_REASON => $reason],
                fn(): string => $this->fetch(
                    $this->http->requestFactory->createRequest('GET', $address->toString()),
                    $metadata->issuer->value,
                ),
            );
        } catch (ZitadelAuthException $e) {
            if ($reason === 'refresh') {
                // Cached keys are tried again as soon as an unknown key would be.
                $this->cache->put($key . ':fresh', '1', self::REFRESH_SECONDS);
            }
            throw $e;
        }
        $this->cache->put($key . ':failed', '0', self::REFRESH_SECONDS);
        $this->cache->put($key, $body, self::LIFE_SECONDS);
        $this->cache->put(self::latest($metadata), $body, self::LIFE_SECONDS);
        $this->cache->put($key . ':fresh', '1', self::STALE_SECONDS);

        return $body;
    }

    /** The cached body, when it holds a usable key. */
    private function stored(string $key): ?string
    {
        $body = $this->cache->get($key);

        return $body !== null && self::find($body, null, null) !== [] ? $body : null;
    }

    private static function latest(ZitadelServerMetadata $metadata): string
    {
        return 'zitadel:keys-latest:' . $metadata->issuer->value;
    }

    /**
     * @param list<ZitadelPublicKey> $found
     * @return non-empty-list<ZitadelPublicKey>
     */
    private static function usable(array $found): array
    {
        return $found !== [] ? $found : throw new ZitadelTokenInvalidException('The signing key of the token is unknown.');
    }

    private static function names(string $body, ZitadelKeyId $keyId): bool
    {
        return array_any(self::find($body, null, null), static fn(ZitadelPublicKey $k): bool => $k->keyId?->value === $keyId->value);
    }

    /** @return non-empty-list<ZitadelPublicKey> */
    private function given(?ZitadelKeyId $keyId, ?string $algorithm): array
    {
        $matching = array_values(array_filter(
            $this->fixed,
            static fn(ZitadelPublicKey $k): bool => ($keyId === null || $k->keyId === null || $k->keyId->value === $keyId->value)
                && ($algorithm === null || $k->algorithm === null || $k->algorithm === $algorithm),
        ));

        return $matching !== [] ? $matching : throw new ZitadelTokenInvalidException('The signing key of the token is unknown.');
    }

    private function fetch(RequestInterface $request, string $issuer): string
    {
        $transport = new Transport($this->http, [$this->http->uriFactory->createUri($issuer)->getHost(), ...$this->allowedPrivateHosts]);
        [$status, $body] = $transport->send($request);
        if ($status !== 200 || self::find($body, null, null) === []) {
            throw new ZitadelServerUnavailableException('The signing keys cannot be read.');
        }

        return $body;
    }

    /** @param array<string, mixed> $jwk */
    private static function verifies(array $jwk): bool
    {
        if (!array_key_exists('key_ops', $jwk)) {
            return true;
        }

        return is_array($jwk['key_ops']) && in_array('verify', $jwk['key_ops'], true);
    }

    /**
     * @return list<ZitadelPublicKey> the keys of the set that sign with the algorithm under the
     *                                key ID; an RSA key that names no algorithm signs RS256 only
     */
    private static function find(string $body, ?ZitadelKeyId $keyId, ?string $algorithm): array
    {
        $keys = Json::object($body)['keys'] ?? null;
        $matching = [];
        foreach (is_array($keys) ? $keys : [] as $entry) {
            $jwk = Json::map($entry);
            if (
                $jwk !== null && ($jwk['use'] ?? null) !== 'enc' && self::verifies($jwk)
                && ($keyId === null || in_array($jwk['kid'] ?? null, [null, '', $keyId->value], true))
            ) {
                if (($jwk['kty'] ?? null) === 'RSA') {
                    $jwk['alg'] ??= 'RS256';
                }
                // A key of an unknown type is skipped, so new types do not break old ones.
                try {
                    $key = ZitadelPublicKey::fromJwk($jwk);
                } catch (ZitadelTokenInvalidException) {
                    continue;
                }
                if ($algorithm === null || $key->algorithm === null || $key->algorithm === $algorithm) {
                    $matching[] = $key;
                }
            }
        }

        return $matching;
    }
}
