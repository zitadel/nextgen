<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Types;

use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Credential\ZitadelIdToken;

/** Wrong on purpose: PHPStan must refuse to take an access token as an ID token. */
final class AccessTokenIsNotIdToken
{
    public function mix(ZitadelAccessToken $access): void
    {
        $this->read($access);
    }

    private function read(ZitadelIdToken $token): void
    {
        $token->reveal();
    }
}
