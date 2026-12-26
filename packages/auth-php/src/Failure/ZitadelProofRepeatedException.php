<?php

declare(strict_types=1);

namespace Zitadel\Auth\Failure;

/**
 * A proof or a message was already used.
 */
final class ZitadelProofRepeatedException extends ZitadelAuthException
{
    #[\Override]
    public ZitadelErrorCode $errorCode {
        get => ZitadelErrorCode::ProofRepeated;
    }
}
