<?php

declare(strict_types=1);

namespace Zitadel\Auth\Authzen;

/**
 * A subject or a resource.
 */
final readonly class ZitadelEntity
{
    public function __construct(public string $type, public string $id) {}
}
