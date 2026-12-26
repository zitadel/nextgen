<?php

declare(strict_types=1);

namespace Zitadel\Auth\Failure;

/**
 * The server refused the renewal of a session.
 */
final class ZitadelRenewalRefusedException extends ZitadelAuthException
{
    #[\Override]
    public ZitadelErrorCode $errorCode {
        get => ZitadelErrorCode::RenewalRefused;
    }
}
