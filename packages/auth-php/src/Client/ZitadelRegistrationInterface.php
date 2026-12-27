<?php

declare(strict_types=1);

namespace Zitadel\Auth\Client;

use Zitadel\Auth\Metadata\ZitadelServerMetadata;

/**
 * Gives a client ID for a login server, or null when it has none for this server.
 */
interface ZitadelRegistrationInterface
{
    public function client(ZitadelServerMetadata $server): ?ZitadelRegisteredClient;
}
