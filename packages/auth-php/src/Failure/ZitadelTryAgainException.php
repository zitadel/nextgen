<?php

declare(strict_types=1);

namespace Zitadel\Auth\Failure;

/**
 * Another worker holds the same job at this moment.
 */
final class ZitadelTryAgainException extends ZitadelTemporaryException
{
    #[\Override]
    public ZitadelErrorCode $errorCode {
        get => ZitadelErrorCode::TryAgain;
    }
}
