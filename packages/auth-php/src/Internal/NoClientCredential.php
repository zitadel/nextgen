<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use Zitadel\Auth\Credential\ZitadelCredentialInterface;
use Zitadel\Auth\Credential\ZitadelTokenRequest;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;

/**
 * The credential of a configuration without a client. Verifying a token needs none, so only a
 * call that sends the client to the login server fails, and it says why.
 */
final readonly class NoClientCredential implements ZitadelCredentialInterface
{
    /**
     * @throws ZitadelConfigInvalidException always: a call that needs the client has none
     */
    #[\Override]
    public function authenticate(ZitadelTokenRequest $request): ZitadelTokenRequest
    {
        throw new ZitadelConfigInvalidException('clientId', 'is required for this call');
    }
}
