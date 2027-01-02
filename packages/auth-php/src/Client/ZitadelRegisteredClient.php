<?php

declare(strict_types=1);

namespace Zitadel\Auth\Client;

use Zitadel\Auth\Credential\ZitadelCredentialInterface;
use Zitadel\Auth\Identifier\ZitadelClientId;

/**
 * The client ID at one login server, with the way to prove it.
 */
final readonly class ZitadelRegisteredClient
{
    public function __construct(
        public ZitadelClientId $clientId,
        public ZitadelCredentialInterface $credential,
    ) {}
}
