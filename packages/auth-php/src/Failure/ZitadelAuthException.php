<?php

declare(strict_types=1);

namespace Zitadel\Auth\Failure;

/**
 * The base of every exception of this library, so one `catch` handles them all.
 *
 * The message never contains a token or the error description of the server.
 */
abstract class ZitadelAuthException extends \RuntimeException implements ZitadelAuthExceptionInterface
{
    public bool $temporary {
        get => false;
    }

    /**
     * @param string|null $standard the standard whose rule failed, such as `RFC 9449`
     * @param string|null $serverError the `error` value of an error answer of the server
     * @param string|null $serverDescription the `error_description` of the server; never log it
     */
    public function __construct(
        string $message = '',
        ?\Throwable $previous = null,
        public readonly ?string $standard = null,
        public readonly ?string $serverError = null,
        public readonly ?string $serverDescription = null,
    ) {
        parent::__construct($message, 0, $previous);
    }
}
