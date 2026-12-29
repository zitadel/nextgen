<?php

declare(strict_types=1);

namespace Zitadel\Auth\Authzen;

/**
 * The resource of a question. A value that starts with `$` is an expression.
 */
final readonly class ZitadelCoazResource implements \JsonSerializable
{
    public function __construct(public string $type, public string $id) {}

    /** @return array<string, string> */
    #[\Override]
    public function jsonSerialize(): array
    {
        return ['type' => $this->type, 'id' => $this->id];
    }
}
