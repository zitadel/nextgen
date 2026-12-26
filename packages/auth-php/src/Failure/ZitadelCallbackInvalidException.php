<?php

declare(strict_types=1);

namespace Zitadel\Auth\Failure;

/**
 * The login answer does not match a login attempt.
 */
final class ZitadelCallbackInvalidException extends ZitadelAuthException
{
    #[\Override]
    public ZitadelErrorCode $errorCode {
        get => ZitadelErrorCode::CallbackInvalid;
    }
}
