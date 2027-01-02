<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use Psr\Clock\ClockInterface;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Port\ZitadelCacheInterface;

/**
 * The revoked tokens and the cache entries of the service token sources of one clock, so of one
 * application.
 *
 * @internal
 */
final class Revocations
{
    public const string PURPOSE = 'service-token';

    /** @var \WeakMap<ClockInterface, self>|null */
    private static ?\WeakMap $all = null;

    /** @var array<string, true> */
    private array $tokens = [];

    /** @var array<string, array{ZitadelCacheInterface, ZitadelSealer, string}> */
    private array $entries = [];

    public static function of(ClockInterface $clock): self
    {
        /** @var \WeakMap<ClockInterface, self> $all */
        $all = self::$all ??= new \WeakMap();

        return $all[$clock] ??= new self();
    }

    public function has(#[\SensitiveParameter] string $token): bool
    {
        return isset($this->tokens[hash('sha256', $token)]);
    }

    public function watch(ZitadelCacheInterface $cache, ZitadelSealer $sealer, string $key): void
    {
        $this->entries[spl_object_id($cache) . ':' . $key] = [$cache, $sealer, $key];
    }

    public function revoke(#[\SensitiveParameter] string $token): void
    {
        $this->tokens[hash('sha256', $token)] = true;
        if (count($this->tokens) > 10_000) {
            unset($this->tokens[array_key_first($this->tokens)]);
        }
        foreach ($this->entries as [$cache, $sealer, $key]) {
            self::forget($cache, $sealer, $key, $token);
        }
    }

    /** Replaces the cache entry with one that reads as absent, if it holds the token. A failing cache is ignored. */
    public static function forget(ZitadelCacheInterface $cache, ZitadelSealer $sealer, string $key, #[\SensitiveParameter] string $token): void
    {
        try {
            $value = $cache->get($key);
            if ($value !== null && (Json::object($sealer->open(self::PURPOSE, $value))['Token'] ?? null) === $token) {
                $cache->put($key, '', 1);
            }
        } catch (\Throwable $e) {
            error_log('revoked token was not removed from the cache: ' . $e::class);
        }
    }
}
