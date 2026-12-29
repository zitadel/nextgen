<?php

declare(strict_types=1);

namespace Zitadel\Auth\Authzen;

/**
 * The question of one tool, prompt or resource.
 */
final readonly class ZitadelCoazEvaluation implements \JsonSerializable
{
    /** @param array<string, mixed> $context */
    public function __construct(
        public string $action,
        public ZitadelCoazResource $resource,
        public array $context = [],
    ) {}

    /** @return array<string, mixed> */
    #[\Override]
    public function jsonSerialize(): array
    {
        $evaluation = [
            'subject' => ['type' => 'identity', 'id' => '$token.sub'],
            'action' => ['name' => $this->action],
            'resource' => $this->resource->jsonSerialize(),
        ];

        return $this->context === [] ? $evaluation : [...$evaluation, 'context' => $this->context];
    }
}
