<?php

declare(strict_types=1);

namespace Zitadel\Auth\Failure;

/**
 * There is no session, or it ended.
 */
final class ZitadelLoginRequiredException extends ZitadelAuthException
{
    #[\Override]
    public ZitadelErrorCode $errorCode {
        get => ZitadelErrorCode::LoginRequired;
    }

    /**
     * @param \Uri\Rfc3986\Uri|null $loginUrl the address that starts a new login, when one is known
     */
    public function __construct(public readonly ?\Uri\Rfc3986\Uri $loginUrl = null, ?\Throwable $previous = null)
    {
        parent::__construct('Login required.', $previous);
    }
}
