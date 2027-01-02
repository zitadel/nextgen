<?php

declare(strict_types=1);

namespace Zitadel\Auth\Metadata;

use Psr\Clock\ClockInterface;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelIssuerMismatchException;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Internal\LenientCache;
use Zitadel\Auth\Internal\SystemClock;
use Zitadel\Auth\Internal\Telemetry;
use Zitadel\Auth\Internal\Transport;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Telemetry\ZitadelAttributes;

/**
 * Reads every server address from the issuer, and keeps the document in the cache for one hour.
 *
 * While the server fails for a short time, the old copy is used for 24 hours at most, and the server
 * is asked again after 30 seconds. An invalid answer is an error.
 */
final readonly class ZitadelDiscovery
{
    private const int FRESH_SECONDS = 3600;

    private const int RETRY_SECONDS = 30;

    private const int KEPT_SECONDS = 86_400;

    private Transport $transport;

    private LenientCache $cache;

    /**
     * @param list<string>|null $trustedHosts hosts that can be private; the issuer host by default.
     *                                        Give an empty list for an issuer that a stranger chose.
     */
    public function __construct(
        private ZitadelIssuer $issuer,
        private ZitadelHttpClient $http,
        ZitadelCacheInterface $cache,
        ?array $trustedHosts = null,
        private ?ZitadelServerMetadata $fixed = null,
        private ClockInterface $clock = new SystemClock(),
    ) {
        $this->cache = new LenientCache($cache);
        $this->transport = new Transport($http, $trustedHosts ?? [$http->uriFactory->createUri($issuer->value)->getHost()]);
    }

    public function metadata(): ZitadelServerMetadata
    {
        if ($this->fixed !== null) {
            return $this->fixed;
        }
        $key = 'zitadel:metadata:' . $this->issuer->value;
        $cached = $this->cache->get($key);
        $entry = $cached === null ? null : Json::object($cached);
        $until = $entry['until'] ?? null;
        $document = Json::map($entry['document'] ?? null);
        try {
            $old = is_int($until) && $document !== null
                ? ZitadelServerMetadata::fromArray($this->issuer, $document)
                : null;
        } catch (ZitadelAuthException) {
            $old = null;
        }
        Telemetry::lookup('metadata', $old !== null);
        if ($old !== null && $until > $this->clock->now()->getTimestamp()) {
            return $old;
        }
        if ($old !== null && !$this->cache->addIfAbsent('zitadel:metadata-retry:' . $this->issuer->value, self::RETRY_SECONDS)) {
            return $old;
        }
        try {
            return Telemetry::span(
                ZitadelAttributes::SPAN_METADATA_FETCH,
                [ZitadelAttributes::SERVER_ADDRESS => $this->http->uriFactory->createUri($this->issuer->value)->getHost()],
                fn(): ZitadelServerMetadata => $this->fetch($key),
            );
        } catch (ZitadelServerUnavailableException $e) {
            return $old ?? throw $e;
        } catch (ZitadelServerRefusedException|ZitadelIssuerMismatchException $e) {
            if ($old !== null) {
                $this->cache->put($key, '{}', 1);
            }
            throw $e;
        }
    }

    private function fetch(string $key): ZitadelServerMetadata
    {
        [$status, $body] = [404, ''];
        foreach ($this->addresses() as $address) {
            [$status, $body] = $this->transport->send(
                $this->http->requestFactory->createRequest('GET', $address)->withHeader('Accept', 'application/json'),
            );
            // Only a missing document leads to the next address.
            if ($status !== 404) {
                break;
            }
        }
        $values = $status === 200 ? Json::object($body) : null;
        if ($values === null) {
            throw new ZitadelServerRefusedException('The server metadata cannot be read.');
        }
        $metadata = ZitadelServerMetadata::fromArray($this->issuer, $values);
        $until = $this->clock->now()->getTimestamp() + self::FRESH_SECONDS;
        $this->cache->put($key, Json::encode(['until' => $until, 'document' => $values]), self::KEPT_SECONDS);

        return $metadata;
    }

    /**
     * OpenID Connect Discovery first, then RFC 8414, which puts the path of the issuer last.
     *
     * @return list<string>
     */
    private function addresses(): array
    {
        $issuer = rtrim($this->issuer->value, '/');
        $uri = $this->http->uriFactory->createUri($issuer);
        $path = $uri->getPath();
        $origin = substr($issuer, 0, strlen($issuer) - strlen($path));

        return [
            $issuer . '/.well-known/openid-configuration',
            $origin . '/.well-known/oauth-authorization-server' . $path,
        ];
    }
}
