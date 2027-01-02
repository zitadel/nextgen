<?php

declare(strict_types=1);

namespace Zitadel\Auth\Failure;

/**
 * The login is too weak or too old for the rule (RFC 9470).
 */
final class ZitadelAssuranceRequiredException extends ZitadelAuthException
{
    #[\Override]
    public ZitadelErrorCode $errorCode {
        get => ZitadelErrorCode::AssuranceRequired;
    }
}
