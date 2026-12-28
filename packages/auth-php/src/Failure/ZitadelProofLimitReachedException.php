<?php

declare(strict_types=1);

namespace Zitadel\Auth\Failure;

/**
 * One user and client hold too many unexpired proofs.
 */
final class ZitadelProofLimitReachedException extends ZitadelTemporaryException
{
    #[\Override]
    public ZitadelErrorCode $errorCode {
        get => ZitadelErrorCode::ProofLimitReached;
    }
}
