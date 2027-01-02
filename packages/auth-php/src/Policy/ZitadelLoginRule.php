<?php

declare(strict_types=1);

namespace Zitadel\Auth\Policy;

/**
 * Asks for a strong or recent login.
 */
final readonly class ZitadelLoginRule implements \JsonSerializable
{
    /** @param list<string> $acr */
    public function __construct(
        public bool $mfa = false,
        public ?int $maxAgeSeconds = null,
        public array $acr = [],
    ) {}

    /** @return array<string, mixed> */
    #[\Override]
    public function jsonSerialize(): array
    {
        return [
            ...($this->mfa ? ['mfa' => true] : []),
            ...($this->maxAgeSeconds === null ? [] : ['maxAgeSeconds' => $this->maxAgeSeconds]),
            ...($this->acr === [] ? [] : ['acr' => $this->acr]),
        ];
    }
}
