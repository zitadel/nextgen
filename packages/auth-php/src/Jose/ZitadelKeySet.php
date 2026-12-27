<?php

declare(strict_types=1);

namespace Zitadel\Auth\Jose;

use Psr\Http\Message\RequestInterface;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Identifier\ZitadelKeyId;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Internal\Telemetry;
use Zitadel\Auth\Internal\Transport;
use Zitadel\Auth\Metadata\ZitadelDiscovery;
use Zitadel\Auth\Metadata\ZitadelServerMetadata;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelHttp;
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

    /**
     * @param list<string> $allowedPrivateHosts hosts that can have a private address
     * @param list<ZitadelPublicKey> $fixed keys given by hand; then `jwks_uri` is never read
     */
    public function __construct(
        private ZitadelDiscovery $discovery,
        private ZitadelHttp $http,
        private ZitadelCacheInterface $cache,
        private array $allowedPrivateHosts = [],
        private array $fixed = [],
    ) {}

    /**
     * @throws ZitadelTokenInvalidException when the server has no such key
     * @throws ZitadelServerUnavailableException when the keys cannot be fetched
     */
    public function key(?ZitadelKeyId $keyId): ZitadelPublicKey
    {
        if ($this->fixed !== []) {
            return $this->given($keyId);
        }
        $metadata = $this->discovery->metadata();
        $address = $metadata->endpoint('jwks_uri');
        $key = 'zitadel:keys:' . $address->toString();
        $cached = $this->cache->get($key);
        $found = $cached === null ? null : self::find($cached, $keyId);
        Telemetry::lookup('keys', $found !== null);
        if ($found !== null) {
            if (!$this->cache->addIfAbsent($key . ':fresh', self::STALE_SECONDS)) {
                return $found;
            }
            try {
                return $this->load($metadata, $address, $key, 'refresh', $keyId);
            } catch (ZitadelTokenInvalidException $e) {
                // The server answered, and it no longer has the key.
                throw $e;
            } catch (ZitadelAuthException) {
                // The cached key still works, so an outage does not stop requests.
                return $found;
            }
        }
        if ($cached !== null && !$this->cache->addIfAbsent($key . ':refresh', self::REFRESH_SECONDS)) {
            // The key can be a new one that the failed fetch would have brought.
            if ($this->cache->get($key . ':failed') === '1') {
                throw new ZitadelServerUnavailableException('The signing keys cannot be read.');
            }
            throw new ZitadelTokenInvalidException('The signing key of the token is unknown.');
        }
        return $this->load($metadata, $address, $key, $cached === null ? 'start' : 'unknown_key', $keyId);
    }

    private function load(
        ZitadelServerMetadata $metadata,
        \Uri\Rfc3986\Uri $address,
        string $key,
        string $reason,
        ?ZitadelKeyId $keyId,
    ): ZitadelPublicKey {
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
        $this->cache->put($key . ':fresh', '1', self::STALE_SECONDS);

        return self::find($body, $keyId)
            ?? throw new ZitadelTokenInvalidException('The signing key of the token is unknown.');
    }

    private function given(?ZitadelKeyId $keyId): ZitadelPublicKey
    {
        $matching = array_values(array_filter(
            $this->fixed,
            static fn(ZitadelPublicKey $k): bool => $keyId === null || $k->keyId === null || $k->keyId->value === $keyId->value,
        ));

        return count($matching) === 1
            ? $matching[0]
            : throw new ZitadelTokenInvalidException('The signing key of the token is unknown.');
    }

    private function fetch(RequestInterface $request, string $issuer): string
    {
        $transport = new Transport($this->http, [$this->http->uriFactory->createUri($issuer)->getHost(), ...$this->allowedPrivateHosts]);
        [$status, $body] = $transport->send($request);
        if ($status !== 200 || !is_array(Json::object($body)['keys'] ?? null)) {
            throw new ZitadelServerUnavailableException('The signing keys cannot be read.');
        }

        return $body;
    }

    /** Without a key ID, only a set with exactly one signing key gives a key. */
    private static function find(string $body, ?ZitadelKeyId $keyId): ?ZitadelPublicKey
    {
        $keys = Json::object($body)['keys'] ?? null;
        $matching = [];
        foreach (is_array($keys) ? $keys : [] as $entry) {
            $jwk = Json::map($entry);
            if (
                $jwk !== null && ($jwk['use'] ?? 'sig') === 'sig'
                && ($keyId === null || ($jwk['kid'] ?? null) === $keyId->value)
            ) {
                // A key of an unknown type is skipped, so new types do not break old ones.
                try {
                    $matching[] = ZitadelPublicKey::fromJwk($jwk);
                } catch (ZitadelTokenInvalidException) {
                }
            }
        }

        return count($matching) === 1 ? $matching[0] : null;
    }
}
