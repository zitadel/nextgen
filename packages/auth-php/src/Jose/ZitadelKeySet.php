<?php

declare(strict_types=1);

namespace Zitadel\Auth\Jose;

use Psr\Http\Message\RequestInterface;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Identifier\ZitadelKeyId;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Internal\Telemetry;
use Zitadel\Auth\Internal\Transport;
use Zitadel\Auth\Metadata\ZitadelDiscovery;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelHttp;
use Zitadel\Auth\Telemetry\ZitadelAttributes;

/**
 * The signing keys of the login server (`jwks_uri`), cached.
 *
 * An unknown key ID loads the keys again, at most once a minute, so a forged key ID cannot
 * flood the server.
 */
final readonly class ZitadelKeySet
{
    private const int LIFE_SECONDS = 3600;
    private const int REFRESH_SECONDS = 60;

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
            return $found;
        }
        if ($cached !== null && !$this->cache->addIfAbsent($key . ':refresh', self::REFRESH_SECONDS)) {
            throw new ZitadelTokenInvalidException('The signing key of the token is unknown.');
        }
        $reason = $cached === null ? 'start' : 'unknown_key';
        Telemetry::count(ZitadelAttributes::METRIC_KEY_FETCHES, [ZitadelAttributes::KEYS_REASON => $reason]);
        $body = Telemetry::span(
            ZitadelAttributes::SPAN_KEYS_FETCH,
            [ZitadelAttributes::KEYS_REASON => $reason],
            fn(): string => $this->fetch(
                $this->http->requestFactory->createRequest('GET', $address->toString()),
                $metadata->issuer->value,
            ),
        );
        $this->cache->put($key, $body, self::LIFE_SECONDS);

        return self::find($body, $keyId)
            ?? throw new ZitadelTokenInvalidException('The signing key of the token is unknown.');
    }

    /** A key without a key ID can have signed any token, when it is the only one. */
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
            throw new ZitadelServerRefusedException('The signing keys cannot be read.');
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
                $matching[] = $jwk;
            }
        }

        return count($matching) === 1 ? ZitadelPublicKey::fromJwk($matching[0]) : null;
    }
}
