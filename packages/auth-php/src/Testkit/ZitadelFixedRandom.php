<?php

declare(strict_types=1);

namespace Zitadel\Auth\Testkit;

use Random\CryptoSafeEngine;

/**
 * A predictable random source for tests. Never use it outside tests.
 */
final class ZitadelFixedRandom implements CryptoSafeEngine
{
    private int $counter = 0;

    public function __construct(private readonly string $bytes = 'zitadel') {}

    #[\Override]
    public function generate(): string
    {
        return substr(hash('sha256', $this->bytes . $this->counter++, true), 0, 8);
    }
}
