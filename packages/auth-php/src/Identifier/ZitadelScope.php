<?php

declare(strict_types=1);

namespace Zitadel\Auth\Identifier;

use Zitadel\Auth\Failure\ZitadelConfigInvalidException;

/**
 * One permission in a token (RFC 6749 section 3.3).
 */
final readonly class ZitadelScope implements \Stringable
{
    /**
     * @throws ZitadelConfigInvalidException when the value is not a scope name
     */
    public function __construct(public string $value)
    {
        if (preg_match('/^[\x21\x23-\x5B\x5D-\x7E]+$/D', $value) !== 1) {
            throw new ZitadelConfigInvalidException('scope', 'is not a scope name');
        }
    }

    #[\Override]
    public function __toString(): string
    {
        return $this->value;
    }
}
