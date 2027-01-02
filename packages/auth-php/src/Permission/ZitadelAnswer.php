<?php

declare(strict_types=1);

namespace Zitadel\Auth\Permission;

/**
 * Yes or no, with a reason.
 */
final readonly class ZitadelAnswer
{
    public function __construct(public bool $allowed, public string $reason = '') {}
}
