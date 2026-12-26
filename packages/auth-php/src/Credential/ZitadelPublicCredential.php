<?php

declare(strict_types=1);

namespace Zitadel\Auth\Credential;

use Zitadel\Auth\Identifier\ZitadelClientId;

/**
 * No secret: the application is known by its client ID and protected by PKCE.
 */
final readonly class ZitadelPublicCredential implements ZitadelCredentialInterface
{
    public function __construct(public ZitadelClientId $clientId) {}

    #[\Override]
    public function authenticate(ZitadelTokenRequest $request): ZitadelTokenRequest
    {
        return $request->withParameter('client_id', $this->clientId->value);
    }
}
