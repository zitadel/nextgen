<?php

declare(strict_types=1);

namespace Zitadel\Auth\Client;

use Zitadel\Auth\Failure\ZitadelConfigInvalidException;

/**
 * Describes the platform that connects to MCP servers.
 */
final readonly class ZitadelClientInfo
{
    /** @param list<string> $redirectUrls */
    public function __construct(
        public string $name,
        public array $redirectUrls,
        public ?string $clientUrl = null,
        public ?string $applicationType = null,
    ) {
        if ($name === '' || $redirectUrls === []) {
            throw new ZitadelConfigInvalidException('clientInfo', 'needs a name and a redirect address');
        }
    }
}
