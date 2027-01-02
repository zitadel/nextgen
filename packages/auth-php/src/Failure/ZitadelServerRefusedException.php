<?php

declare(strict_types=1);

namespace Zitadel\Auth\Failure;

/**
 * The server refused a standard, or its metadata lacks an address.
 */
final class ZitadelServerRefusedException extends ZitadelAuthException
{
    /**
     * @param string|null $consentUrl the `consent_url` of a `consent_required` answer; it is never fetched
     * @param string|null $consentCause the `cause` of a `consent_required` answer
     */
    public function __construct(
        string $message = '',
        ?\Throwable $previous = null,
        ?string $standard = null,
        ?string $serverError = null,
        ?string $serverDescription = null,
        public readonly ?string $consentUrl = null,
        public readonly ?string $consentCause = null,
    ) {
        parent::__construct($message, $previous, $standard, $serverError, $serverDescription);
    }

    #[\Override]
    public ZitadelErrorCode $errorCode {
        get => ZitadelErrorCode::ServerRefused;
    }
}
