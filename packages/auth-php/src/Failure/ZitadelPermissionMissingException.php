<?php

declare(strict_types=1);

namespace Zitadel\Auth\Failure;

/**
 * The caller lacks a scope, a role or a team.
 */
final class ZitadelPermissionMissingException extends ZitadelAuthException
{
    #[\Override]
    public ZitadelErrorCode $errorCode {
        get => ZitadelErrorCode::PermissionMissing;
    }
}
