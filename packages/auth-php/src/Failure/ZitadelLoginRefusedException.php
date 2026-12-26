<?php

declare(strict_types=1);

namespace Zitadel\Auth\Failure;

/**
 * The login server or the login hook refused the login.
 */
final class ZitadelLoginRefusedException extends ZitadelAuthException
{
    #[\Override]
    public ZitadelErrorCode $errorCode {
        get => ZitadelErrorCode::LoginRefused;
    }

    /** For a login hook that refuses a login. */
    public static function because(string $reason): self
    {
        return new self($reason);
    }
}
