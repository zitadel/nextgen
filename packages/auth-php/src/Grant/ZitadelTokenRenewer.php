<?php

declare(strict_types=1);

namespace Zitadel\Auth\Grant;

use Zitadel\Auth\Credential\ZitadelRefreshToken;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Failure\ZitadelRenewalRefusedException;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Internal\Base64Url;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Internal\Telemetry;
use Zitadel\Auth\Port\ZitadelServices;

/**
 * Renews tokens once for parallel requests.
 *
 * The result stays sealed in the cache for 60 seconds, keyed by a hash of the old refresh token,
 * so a request that still sends the old cookie gets the new tokens.
 */
final readonly class ZitadelTokenRenewer
{
    private const string PURPOSE = 'renewal';
    private const int REUSE_SECONDS = 60;
    private const int LEASE_SECONDS = 30;
    private const int WAIT_SECONDS = 10;

    public function __construct(
        private ZitadelTokenClient $client,
        private ZitadelSealer $sealer,
        private ZitadelServices $services,
    ) {}

    /**
     * @throws ZitadelRenewalRefusedException when the server refuses the refresh token
     */
    public function renew(ZitadelRefreshGrant $grant): ZitadelTokenSet
    {
        $resource = (string) $grant->resource;
        $key = 'zitadel:renewal:' . Base64Url::encode(hash('sha256', $grant->refreshToken->reveal(), true)) . ':' . Base64Url::encode(hash('sha256', $resource, true));

        return $this->lookup($key) ?? $this->services->locker->withLock(
            $key,
            self::LEASE_SECONDS,
            self::WAIT_SECONDS,
            fn(): ZitadelTokenSet => $this->lookup($key) ?? $this->send($grant, $key),
        );
    }

    private function send(ZitadelRefreshGrant $grant, string $key): ZitadelTokenSet
    {
        try {
            $set = $this->client->send($grant);
        } catch (ZitadelServerRefusedException $e) {
            // ZITADEL v4 answers a used refresh token with invalid_request.
            if ($e->serverError !== 'invalid_grant' && $e->serverError !== 'invalid_request') {
                throw $e;
            }
            throw new ZitadelRenewalRefusedException(
                'The renewal was refused.',
                $e,
                serverError: $e->serverError,
                serverDescription: $e->serverDescription,
            );
        }
        if ($set->refreshToken === null) {
            $set = new ZitadelTokenSet(
                $set->accessToken,
                $set->expiresAt,
                new ZitadelRefreshToken($grant->refreshToken->reveal()),
                $set->idToken,
                $set->scopes,
            );
        }
        try {
            $sealed = $this->sealer->seal(self::PURPOSE, Json::encode($set->toArray()));
            $this->services->cache->put($key, $sealed, self::REUSE_SECONDS);
        } catch (ZitadelStoreUnavailableException) {
            $this->services->logger->warning('Renewed tokens were not cached.');
        }

        return $set;
    }

    /**
     * The answer changes when another process writes the cache.
     *
     * @phpstan-impure
     */
    private function lookup(string $key): ?ZitadelTokenSet
    {
        try {
            $value = $this->services->cache->get($key);
            Telemetry::lookup('renewal', $value !== null);
            $data = $value === null ? null : Json::object($this->sealer->open(self::PURPOSE, $value));
        } catch (ZitadelStoreUnavailableException|ZitadelTokenInvalidException) {
            return null;
        }

        return $data === null ? null : ZitadelTokenSet::fromArray($data);
    }
}
