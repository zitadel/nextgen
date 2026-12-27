<?php

declare(strict_types=1);

namespace Zitadel\Auth\Authorize;

use Zitadel\Auth\Identifier\ZitadelIssuer;

/**
 * The parameters of the callback, with what the attempt expects.
 */
final readonly class ZitadelAuthorizeAnswer
{
    /** @param array<array-key, mixed> $parameters */
    public function __construct(
        public array $parameters,
        public string $state,
        public ZitadelIssuer $issuer,
        public bool $issuerRequired = false,
        #[\SensitiveParameter]
        public ?string $verifier = null,
    ) {}

    /** Null when the parameter is missing or is not one text. */
    public function parameter(string $name): ?string
    {
        $value = $this->parameters[$name] ?? null;

        return is_string($value) ? $value : null;
    }
}
