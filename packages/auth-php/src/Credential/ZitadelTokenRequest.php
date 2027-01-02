<?php

declare(strict_types=1);

namespace Zitadel\Auth\Credential;

/**
 * One request to the token endpoint, before it is sent. It is immutable.
 */
final readonly class ZitadelTokenRequest
{
    /**
     * @param array<string, string|list<string>> $parameters the form fields
     * @param array<string, string> $headers
     */
    public function __construct(
        public \Uri\Rfc3986\Uri $endpoint,
        #[\SensitiveParameter]
        public array $parameters = [],
        #[\SensitiveParameter]
        public array $headers = [],
    ) {}

    #[\NoDiscard]
    public function withParameter(string $name, #[\SensitiveParameter] string $value): self
    {
        return new self($this->endpoint, [...$this->parameters, $name => $value], $this->headers);
    }

    #[\NoDiscard]
    public function withHeader(string $name, #[\SensitiveParameter] string $value): self
    {
        return new self($this->endpoint, $this->parameters, [...$this->headers, $name => $value]);
    }

    /** @return array<string, mixed> */
    public function __debugInfo(): array
    {
        return [
            'endpoint' => $this->endpoint->toString(),
            'parameters' => array_keys($this->parameters),
            'headers' => array_keys($this->headers),
        ];
    }
}
