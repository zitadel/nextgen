<?php

declare(strict_types=1);

namespace Zitadel\Auth\Testkit;

use Random\CryptoSafeEngine;

/**
 * A predictable random source for tests. Never use it outside tests.
 */
final class ZitadelFixedRandom implements CryptoSafeEngine
{
    private int $offset = 0;

    /** @param non-empty-string $bytes given again and again, in this order */
    public function __construct(private readonly string $bytes = 'zitadel') {}

    #[\Override]
    public function generate(): string
    {
        $length = strlen($this->bytes);
        $next = '';
        for ($i = 0; $i < 8; $i++) {
            $next .= $this->bytes[$this->offset % $length];
            $this->offset++;
        }

        return $next;
    }
}
