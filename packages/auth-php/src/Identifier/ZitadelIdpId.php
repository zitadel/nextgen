<?php

declare(strict_types=1);

namespace Zitadel\Auth\Identifier;

use Zitadel\Auth\Failure\ZitadelConfigInvalidException;

/**
 * One identity provider, the hint of a login.
 */
final readonly class ZitadelIdpId implements \Stringable
{
    /**
     * @throws ZitadelConfigInvalidException when the value is empty
     */
    public function __construct(public string $value)
    {
        if ($value === '') {
            throw new ZitadelConfigInvalidException('idpId', 'must not be empty');
        }
    }

    #[\Override]
    public function __toString(): string
    {
        return $this->value;
    }
}
