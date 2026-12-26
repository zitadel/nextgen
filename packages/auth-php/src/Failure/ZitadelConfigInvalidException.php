<?php

declare(strict_types=1);

namespace Zitadel\Auth\Failure;

/**
 * A setting or a part is wrong or missing.
 */
final class ZitadelConfigInvalidException extends ZitadelAuthException
{
    #[\Override]
    public ZitadelErrorCode $errorCode {
        get => ZitadelErrorCode::ConfigInvalid;
    }

    /**
     * @param string $field the name of the wrong or missing value, such as `lifetime.max`
     */
    public function __construct(public readonly string $field, string $reason, ?\Throwable $previous = null)
    {
        parent::__construct(sprintf('Invalid configuration "%s": %s', $field, $reason), $previous);
    }
}
