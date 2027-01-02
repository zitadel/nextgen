<?php

declare(strict_types=1);

namespace Zitadel\Auth\Dialect;

use Zitadel\Auth\Credential\ZitadelAccessToken;

/**
 * Turns an access token into the caller. A token for another audience is refused.
 */
interface ZitadelTokenVerifierInterface
{
    public function verify(#[\SensitiveParameter] ZitadelAccessToken $token, ZitadelExpectation $want): ZitadelPrincipal;
}
