<?php

declare(strict_types=1);

namespace Zitadel\Auth\Identifier;

use Zitadel\Auth\Failure\ZitadelConfigInvalidException;

/**
 * One session of the application.
 */
final readonly class ZitadelSessionId implements \Stringable
{
    /**
     * @throws ZitadelConfigInvalidException when the value is empty
     */
    public function __construct(public string $value)
    {
        if ($value === '') {
            throw new ZitadelConfigInvalidException('sessionId', 'must not be empty');
        }
    }

    #[\Override]
    public function __toString(): string
    {
        return $this->value;
    }
}
