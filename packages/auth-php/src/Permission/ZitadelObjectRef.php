<?php

declare(strict_types=1);

namespace Zitadel\Auth\Permission;

use Zitadel\Auth\Failure\ZitadelConfigInvalidException;

/**
 * One object, by its type and ID.
 */
final readonly class ZitadelObjectRef
{
    public function __construct(public string $type, public string $id)
    {
        if ($type === '' || $id === '') {
            throw new ZitadelConfigInvalidException('object', 'needs a type and an ID');
        }
    }
}
