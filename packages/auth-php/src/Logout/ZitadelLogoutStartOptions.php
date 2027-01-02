<?php

declare(strict_types=1);

namespace Zitadel\Auth\Logout;

/**
 * What one logout does.
 */
final readonly class ZitadelLogoutStartOptions
{
    public function __construct(
        public ?string $returnTo = null,
        public bool $revokeTokens = false,
    ) {}
}
