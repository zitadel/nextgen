<?php

declare(strict_types=1);

namespace Zitadel\Auth\Credential;

use Zitadel\Auth\Identifier\ZitadelClientId;

/**
 * A client secret, sent in the `Authorization` header (the default) or in the body.
 */
final readonly class ZitadelSecretCredential implements ZitadelCredentialInterface
{
    public function __construct(
        public ZitadelClientId $clientId,
        private ZitadelSecret $secret,
        private bool $inBody = false,
    ) {}

    #[\Override]
    public function authenticate(ZitadelTokenRequest $request): ZitadelTokenRequest
    {
        if ($this->inBody) {
            return $request
                ->withParameter('client_id', $this->clientId->value)
                ->withParameter('client_secret', $this->secret->reveal());
        }

        // RFC 6749 section 2.3.1: both parts are form-encoded before they are joined.
        $pair = urlencode($this->clientId->value) . ':' . urlencode($this->secret->reveal());

        return $request->withHeader('Authorization', 'Basic ' . base64_encode($pair));
    }
}
