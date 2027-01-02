<?php

declare(strict_types=1);

namespace Zitadel\Auth\Failure;

/**
 * The token is no longer valid in time.
 */
final class ZitadelTokenExpiredException extends ZitadelAuthException
{
    #[\Override]
    public ZitadelErrorCode $errorCode {
        get => ZitadelErrorCode::TokenExpired;
    }
}
