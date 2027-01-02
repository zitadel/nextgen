<?php

declare(strict_types=1);

namespace Zitadel\Auth\Failure;

/**
 * A signer or key service of the application failed.
 */
final class ZitadelCredentialFailedException extends ZitadelTemporaryException
{
    #[\Override]
    public ZitadelErrorCode $errorCode {
        get => ZitadelErrorCode::CredentialFailed;
    }
}
