<?php

declare(strict_types=1);

namespace Zitadel\Auth\Failure;

/**
 * A server names a login server that the application does not accept.
 */
final class ZitadelIssuerNotAllowedException extends ZitadelAuthException
{
    #[\Override]
    public ZitadelErrorCode $errorCode {
        get => ZitadelErrorCode::IssuerNotAllowed;
    }
}
