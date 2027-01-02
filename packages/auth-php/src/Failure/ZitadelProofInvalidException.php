<?php

declare(strict_types=1);

namespace Zitadel\Auth\Failure;

/**
 * A proof or signature does not match the token or request.
 */
final class ZitadelProofInvalidException extends ZitadelAuthException
{
    #[\Override]
    public ZitadelErrorCode $errorCode {
        get => ZitadelErrorCode::ProofInvalid;
    }
}
