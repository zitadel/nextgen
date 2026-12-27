<?php

declare(strict_types=1);

namespace Zitadel\Auth\Policy;

/**
 * Asks for an active team. With `argument`, that argument of the call must name the team.
 */
final readonly class ZitadelTeamRule implements \JsonSerializable
{
    public function __construct(public ?string $argument = null, public bool $required = true) {}

    /** @return array<string, string|bool> */
    #[\Override]
    public function jsonSerialize(): array
    {
        return [
            ...($this->required ? ['required' => true] : []),
            ...($this->argument === null ? [] : ['argument' => $this->argument]),
        ];
    }
}
