<?php

declare(strict_types=1);

namespace Zitadel\Auth\Failure;

/**
 * The server refused a standard, or its metadata lacks an address.
 */
final class ZitadelServerRefusedException extends ZitadelAuthException
{
    #[\Override]
    public ZitadelErrorCode $errorCode {
        get => ZitadelErrorCode::ServerRefused;
    }
}
