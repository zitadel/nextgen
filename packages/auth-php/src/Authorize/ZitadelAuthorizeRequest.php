<?php

declare(strict_types=1);

namespace Zitadel\Auth\Authorize;

/**
 * The parameters of one authorization request while the steps build it. It is immutable.
 */
final readonly class ZitadelAuthorizeRequest
{
    /** @param array<string, string|list<string>> $parameters */
    public function __construct(
        public array $parameters = [],
        public ?string $state = null,
        public ?string $nonce = null,
        #[\SensitiveParameter]
        public ?string $verifier = null,
    ) {}

    /** @param string|list<string> $value a list repeats the name */
    #[\NoDiscard]
    public function withParameter(string $name, string|array $value): self
    {
        return clone($this, ['parameters' => [...$this->parameters, $name => $value]]);
    }

    #[\NoDiscard]
    public function withState(string $state): self
    {
        return clone($this, ['state' => $state]);
    }

    #[\NoDiscard]
    public function withNonce(string $nonce): self
    {
        return clone($this, ['nonce' => $nonce]);
    }

    #[\NoDiscard]
    public function withVerifier(#[\SensitiveParameter] string $verifier): self
    {
        return clone($this, ['verifier' => $verifier]);
    }
}
