<?php

declare(strict_types=1);

namespace Zitadel\Auth\Resource;

use Psr\Clock\ClockInterface;
use Zitadel\Auth\Dialect\ZitadelDialectInterface;
use Zitadel\Auth\Grant\ZitadelTokenClient;
use Zitadel\Auth\Jose\ZitadelAlgorithmInterface;
use Zitadel\Auth\Jose\ZitadelKeySet;
use Zitadel\Auth\Port\ZitadelCacheInterface;

/**
 * Builds token verifiers from the shared parts.
 */
final readonly class ZitadelVerifiers
{
    /** @param list<ZitadelAlgorithmInterface> $algorithms */
    public function __construct(
        private ZitadelKeySet $keys,
        private ZitadelTokenClient $client,
        private ZitadelDialectInterface $dialect,
        private ZitadelCacheInterface $cache,
        private ClockInterface $clock,
        private array $algorithms,
        private int $leeway = 60,
    ) {}

    public function local(): ZitadelLocalVerifier
    {
        return new ZitadelLocalVerifier($this->keys, $this->dialect, $this->clock, $this->algorithms, $this->leeway);
    }

    public function remote(?\DateInterval $cacheFor = null): ZitadelRemoteVerifier
    {
        $cacheForSeconds = $cacheFor === null ? 0 : new \DateTimeImmutable('@0')->add($cacheFor)->getTimestamp();

        return new ZitadelRemoteVerifier($this->client, $this->dialect, $this->cache, $this->clock, $cacheForSeconds, $this->leeway);
    }
}
