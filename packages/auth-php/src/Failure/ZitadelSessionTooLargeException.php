<?php

declare(strict_types=1);

namespace Zitadel\Auth\Failure;

/**
 * The sealed session is too large for a cookie.
 */
final class ZitadelSessionTooLargeException extends ZitadelAuthException
{
    #[\Override]
    public ZitadelErrorCode $errorCode {
        get => ZitadelErrorCode::SessionTooLarge;
    }
}
