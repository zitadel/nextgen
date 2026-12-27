<?php

declare(strict_types=1);

namespace Zitadel\Auth\Policy;

/**
 * Describes a server before a client connects (SEP-2127, a draft). It never lists tools.
 */
final readonly class ZitadelServerCard
{
    public function __construct(
        public string $name,
        public string $version,
        public string $description,
        public ?string $websiteUrl = null,
        public ?string $title = null,
    ) {}
}
