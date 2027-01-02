<?php

declare(strict_types=1);

namespace Zitadel\Auth\Port;

/**
 * Who a key counts against, and how many keys that owner can hold.
 */
final readonly class ZitadelQuota
{
    public function __construct(public string $owner, public int $limit) {}
}
