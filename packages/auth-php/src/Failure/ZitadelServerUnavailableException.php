<?php

declare(strict_types=1);

namespace Zitadel\Auth\Failure;

/**
 * The server did not answer in time, or answered 429 or 5xx.
 */
final class ZitadelServerUnavailableException extends ZitadelTemporaryException
{
    #[\Override]
    public ZitadelErrorCode $errorCode {
        get => ZitadelErrorCode::ServerUnavailable;
    }
}
