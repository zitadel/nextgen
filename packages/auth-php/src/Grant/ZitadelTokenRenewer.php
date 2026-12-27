<?php

declare(strict_types=1);

namespace Zitadel\Auth\Grant;

use Zitadel\Auth\Credential\ZitadelRefreshToken;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Failure\ZitadelRenewalRefusedException;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Identifier\ZitadelScope;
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
    private const string NO_TIME = '0001-01-01T00:00:00Z';

    public function __construct(
        private ZitadelTokenClient $client,
        private ZitadelSealer $sealer,
        private ZitadelServices $services,
    ) {}

    /**
     * @throws ZitadelRenewalRefusedException when the server refuses the refresh token
     */
    /**
     * Callers with the same refresh token wait for each other, also for different APIs, because
     * a refresh token is used once.
     */
    public function renew(ZitadelRefreshGrant $grant): ZitadelTokenSet
    {
        $resource = (string) $grant->resource;
        $key = 'zitadel:renewal:' . Base64Url::encode(hash('sha256', $grant->refreshToken->reveal(), true));

        return $this->set($this->lookup($key), $resource) ?? $this->services->locker->withLock(
            $key,
            self::LEASE_SECONDS,
            self::WAIT_SECONDS,
            function () use ($grant, $key, $resource): ZitadelTokenSet {
                $entry = $this->lookup($key);

                return $this->set($entry, $resource) ?? $this->send($grant, $key, $entry);
            },
        );
    }

    /** @param array<string, mixed> $entry */
    private function send(ZitadelRefreshGrant $grant, string $key, array $entry): ZitadelTokenSet
    {
        // The token that another API got last is the one that still works.
        $latest = $entry['RefreshToken'] ?? null;
        if (is_string($latest) && $latest !== '') {
            $grant = new ZitadelRefreshGrant(new ZitadelRefreshToken($latest), $grant->scopes, $grant->resource);
        }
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
        $sets = Json::map($entry['Sets'] ?? null) ?? [];
        // The names and the time format are those of all libraries.
        $sets[(string) $grant->resource] = [
            'AccessToken' => $set->accessToken->reveal(),
            'ExpiresAt' => $set->expiresAt === null ? self::NO_TIME : gmdate('Y-m-d\TH:i:s\Z', $set->expiresAt),
            'IDToken' => $set->idToken?->reveal() ?? '',
            'Scopes' => $set->scopes === [] ? null : array_map(static fn(ZitadelScope $s): string => $s->value, $set->scopes),
        ];
        try {
            $sealed = $this->sealer->seal(self::PURPOSE, Json::encode([
                'RefreshToken' => $set->refreshToken?->reveal() ?? '',
                'Sets' => (object) $sets,
            ]));
            $this->services->cache->put($key, $sealed, self::REUSE_SECONDS);
        } catch (ZitadelStoreUnavailableException) {
            $this->services->logger->warning('Renewed tokens were not cached.');
        }

        return $set;
    }

    /** @param array<string, mixed> $entry what one refresh token was spent for */
    private function set(array $entry, string $resource): ?ZitadelTokenSet
    {
        $cached = Json::map((Json::map($entry['Sets'] ?? null) ?? [])[$resource] ?? null);
        if ($cached === null) {
            return null;
        }
        $expires = $cached['ExpiresAt'] ?? null;
        $time = is_string($expires) && $expires !== self::NO_TIME ? strtotime($expires) : false;

        return ZitadelTokenSet::fromArray([
            'access_token' => $cached['AccessToken'] ?? null,
            'expires_at' => $time === false ? null : $time,
            'refresh_token' => $entry['RefreshToken'] ?? null,
            'id_token' => $cached['IDToken'] ?? null,
            'scopes' => $cached['Scopes'] ?? [],
        ]);
    }

    /** @return array<string, mixed> */
    private function lookup(string $key): array
    {
        try {
            $value = $this->services->cache->get($key);
            Telemetry::lookup('renewal', $value !== null);
            $data = $value === null ? null : Json::object($this->sealer->open(self::PURPOSE, $value));
        } catch (ZitadelStoreUnavailableException|ZitadelTokenInvalidException) {
            return [];
        }

        return $data ?? [];
    }
}
