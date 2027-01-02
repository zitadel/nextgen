<?php

declare(strict_types=1);

namespace Zitadel\Auth\Client;

/**
 * Keeps the login attempts and tokens of the MCP client. `take` must be atomic.
 */
interface ZitadelTokenStoreInterface
{
    public function get(string $key): ?string;

    public function put(string $key, string $value, ?int $lifeSeconds = null): void;

    public function take(string $key): ?string;
}
