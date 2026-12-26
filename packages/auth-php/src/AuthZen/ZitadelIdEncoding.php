<?php

declare(strict_types=1);

namespace Zitadel\Auth\AuthZen;

/**
 * How types and IDs are written. ZITADEL takes them as they are; an OpenFGA server does not.
 */
enum ZitadelIdEncoding: string
{
    case None = 'none';
    case OpenFga = 'openfga';
}
