<?php

declare(strict_types=1);

namespace Zitadel\Auth\Permission;

use Zitadel\Auth\Failure\ZitadelConfigInvalidException;

/**
 * A business action on an object, such as `orders.refund`.
 */
final readonly class ZitadelAction implements \Stringable
{
    public function __construct(public string $name)
    {
        if ($name === '') {
            throw new ZitadelConfigInvalidException('action', 'must not be empty');
        }
    }

    #[\Override]
    public function __toString(): string
    {
        return $this->name;
    }
}
