<?php

declare(strict_types=1);

namespace Zitadel\Auth\Failure;

/**
 * The metadata or the login answer names another issuer.
 */
final class ZitadelIssuerMismatchException extends ZitadelAuthException
{
    #[\Override]
    public ZitadelErrorCode $errorCode {
        get => ZitadelErrorCode::IssuerMismatch;
    }
}
