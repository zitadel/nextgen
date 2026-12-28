<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests;

use Zitadel\Auth\Port\ZitadelAddOutcome;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelQuota;

/** A cache that can fail, and that can run something before it stores a value. */
final class HookedCache implements ZitadelCacheInterface
{
    public bool $broken = false;

    /** @var (\Closure(string): void)|null */
    public ?\Closure $beforePut = null;

    public function __construct(private readonly ZitadelCacheInterface $inner) {}

    #[\Override]
    public function get(string $key): ?string
    {
        return $this->broken && str_starts_with($key, 'zitadel:token:') ? throw new \RuntimeException('down') : $this->inner->get($key);
    }

    #[\Override]
    public function put(string $key, string $value, int $lifeSeconds): void
    {
        if ($this->broken && str_starts_with($key, 'zitadel:token:')) {
            throw new \RuntimeException('down');
        }
        $hook = $this->beforePut;
        if ($hook !== null && str_starts_with($key, 'zitadel:token:')) {
            $this->beforePut = null;
            $hook($key);
        }
        $this->inner->put($key, $value, $lifeSeconds);
    }

    #[\Override]
    public function addIfAbsent(string $key, int $lifeSeconds): bool
    {
        return $this->inner->addIfAbsent($key, $lifeSeconds);
    }

    #[\Override]
    public function addWithinLimit(string $key, int $lifeSeconds, ZitadelQuota $quota): ZitadelAddOutcome
    {
        return $this->inner->addWithinLimit($key, $lifeSeconds, $quota);
    }
}
