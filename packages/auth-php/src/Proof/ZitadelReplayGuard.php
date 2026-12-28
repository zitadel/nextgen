<?php

declare(strict_types=1);

namespace Zitadel\Auth\Proof;

use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelProofLimitReachedException;
use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;
use Zitadel\Auth\Internal\Base64Url;
use Zitadel\Auth\Internal\Telemetry;
use Zitadel\Auth\Port\ZitadelAddOutcome;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelQuota;
use Zitadel\Auth\Telemetry\ZitadelAttributes;

/**
 * Refuses a value that was seen before. With several servers the cache must be shared. A failing
 * cache throws, so the check fails closed.
 */
final readonly class ZitadelReplayGuard
{
    public function __construct(private ZitadelCacheInterface $cache) {}

    /**
     * True when the value is new. It is remembered for the time.
     *
     * @param ZitadelQuota|null $quota counts the value against an owner; a new value of an owner
     *                                 that is at the limit is refused
     * @throws ZitadelStoreUnavailableException
     * @throws ZitadelProofLimitReachedException
     */
    public function first(string $kind, string $value, int $lifeSeconds, ?ZitadelQuota $quota = null): bool
    {
        $key = 'zitadel:replay:' . $kind . ':' . self::digest($value);
        $life = max(1, $lifeSeconds);
        $first = $quota === null ? $this->cache->addIfAbsent($key, $life) : $this->within($key, $life, $quota);
        if (!$first) {
            Telemetry::count(ZitadelAttributes::METRIC_REPEATED_PROOFS, [ZitadelAttributes::PROOF_KIND => $kind]);
        }

        return $first;
    }

    private function within(string $key, int $lifeSeconds, ZitadelQuota $quota): bool
    {
        $hashed = new ZitadelQuota('zitadel:replay:owner:' . self::digest($quota->owner), $quota->limit);
        try {
            $outcome = $this->cache->addWithinLimit($key, $lifeSeconds, $hashed);
        } catch (ZitadelAuthException $e) {
            throw $e;
        } catch (\Throwable $e) {
            // Also an answer that is no outcome.
            throw ZitadelStoreUnavailableException::because($e);
        }

        return match ($outcome) {
            ZitadelAddOutcome::Added => true,
            ZitadelAddOutcome::Present => false,
            ZitadelAddOutcome::OverLimit => throw new ZitadelProofLimitReachedException('Too many unexpired proofs.'),
        };
    }

    /** The base64url of the SHA-256 of the value. */
    private static function digest(string $value): string
    {
        return Base64Url::encode(hash('sha256', $value, true));
    }
}
