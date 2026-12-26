<?php

declare(strict_types=1);

namespace Zitadel\Auth\Dialect;

/**
 * Whether the caller is a person or a service.
 */
enum ZitadelPrincipalKind: string
{
    case User = 'user';
    case Service = 'service';
}
