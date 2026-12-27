<?php

declare(strict_types=1);

namespace Zitadel\Auth\Client;

use Zitadel\Auth\Credential\ZitadelCredentialInterface;
use Zitadel\Auth\Credential\ZitadelPublicCredential;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Metadata\ZitadelServerMetadata;

/**
 * A client ID that an administrator registered at one login server. Without a credential the
 * client is public.
 */
final readonly class ZitadelFixedRegistration implements ZitadelRegistrationInterface
{
    private ZitadelRegisteredClient $registered;

    public function __construct(
        private ZitadelIssuer $issuer,
        ZitadelClientId $clientId,
        ?ZitadelCredentialInterface $credential = null,
    ) {
        $this->registered = new ZitadelRegisteredClient($clientId, $credential ?? new ZitadelPublicCredential($clientId));
    }

    #[\Override]
    public function client(ZitadelServerMetadata $server): ?ZitadelRegisteredClient
    {
        return $server->issuer->value === $this->issuer->value ? $this->registered : null;
    }
}
