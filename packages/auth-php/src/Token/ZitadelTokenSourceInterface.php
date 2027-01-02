<?php

declare(strict_types=1);

namespace Zitadel\Auth\Token;

use Zitadel\Auth\Credential\ZitadelAccessToken;

/**
 * Gives a current access token for one caller.
 */
interface ZitadelTokenSourceInterface
{
    public function token(): ZitadelAccessToken;
}
