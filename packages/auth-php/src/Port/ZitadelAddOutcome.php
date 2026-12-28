<?php

declare(strict_types=1);

namespace Zitadel\Auth\Port;

/**
 * What `ZitadelCacheInterface::addWithinLimit` did.
 */
enum ZitadelAddOutcome: string
{
    case Added = 'added';
    case Present = 'present';
    case OverLimit = 'over_limit';
}
