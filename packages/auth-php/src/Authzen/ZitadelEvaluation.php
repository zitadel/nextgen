<?php

declare(strict_types=1);

namespace Zitadel\Auth\Authzen;

/**
 * One question for a policy decision point.
 */
final readonly class ZitadelEvaluation
{
    /** @param array<string, mixed> $context */
    public function __construct(
        public ZitadelEntity $subject,
        public string $action,
        public ZitadelEntity $resource,
        public array $context = [],
    ) {}
}
