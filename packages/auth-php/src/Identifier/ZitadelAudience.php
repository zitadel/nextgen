<?php

declare(strict_types=1);

namespace Zitadel\Auth\Identifier;

use Zitadel\Auth\Failure\ZitadelConfigInvalidException;

/**
 * One value that `aud` must contain, compared character for character.
 */
final readonly class ZitadelAudience implements \Stringable
{
    /**
     * @throws ZitadelConfigInvalidException when the value is empty
     */
    public function __construct(public string $value)
    {
        if ($value === '') {
            throw new ZitadelConfigInvalidException('audience', 'must not be empty');
        }
    }

    public static function fromResourceUrl(ZitadelResourceUrl $resource): self
    {
        return new self($resource->value);
    }

    #[\Override]
    public function __toString(): string
    {
        return $this->value;
    }
}
