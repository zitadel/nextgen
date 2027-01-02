<?php

declare(strict_types=1);

namespace Zitadel\Auth\Credential;

/**
 * Adds the proof of the identity of the application to a token request.
 */
interface ZitadelCredentialInterface
{
    public function authenticate(ZitadelTokenRequest $request): ZitadelTokenRequest;
}
