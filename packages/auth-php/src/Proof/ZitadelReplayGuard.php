<?php

declare(strict_types=1);

namespace Zitadel\Auth\Proof;

use Zitadel\Auth\Internal\Base64Url;
use Zitadel\Auth\Internal\Telemetry;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Telemetry\ZitadelAttributes;

/**
 * Refuses a value that was seen before. With several servers the cache must be shared. A failing
 * cache throws, so the check fails closed.
 */
final readonly class ZitadelReplayGuard
{
    public function __construct(private ZitadelCacheInterface $cache) {}

    /** True when the value is new. It is remembered for the time. */
    public function first(string $kind, string $value, int $lifeSeconds): bool
    {
        $first = $this->cache->addIfAbsent('zitadel:replay:' . $kind . ':' . Base64Url::encode(hash('sha256', $value, true)), max(1, $lifeSeconds));
        if (!$first) {
            Telemetry::count(ZitadelAttributes::METRIC_REPEATED_PROOFS, [ZitadelAttributes::PROOF_KIND => $kind]);
        }

        return $first;
    }
}
