<?php

declare(strict_types=1);

namespace Zitadel\Auth\Failure;

use Zitadel\Auth\Session\ZitadelUserSession;

/**
 * The token is wrong or cannot be opened.
 */
final class ZitadelTokenInvalidException extends ZitadelAuthException
{
    /**
     * @param ZitadelUserSession|null $session set by `tokens->accessTokenFor()` when it refuses a
     *                                         new token: save it, because the refresh token changed
     */
    public function __construct(
        string $message = '',
        ?\Throwable $previous = null,
        ?string $standard = null,
        ?string $serverError = null,
        ?string $serverDescription = null,
        public readonly ?ZitadelUserSession $session = null,
    ) {
        parent::__construct($message, $previous, $standard, $serverError, $serverDescription);
    }

    #[\Override]
    public ZitadelErrorCode $errorCode {
        get => ZitadelErrorCode::TokenInvalid;
    }
}
