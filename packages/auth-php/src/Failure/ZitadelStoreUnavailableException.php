<?php

declare(strict_types=1);

namespace Zitadel\Auth\Failure;

/**
 * The session store, the cache or the locker failed.
 */
final class ZitadelStoreUnavailableException extends ZitadelTemporaryException
{
    #[\Override]
    public ZitadelErrorCode $errorCode {
        get => ZitadelErrorCode::StoreUnavailable;
    }

    /** For an own store, cache or locker that failed. */
    public static function because(\Throwable $previous): self
    {
        return new self('The store cannot be used.', $previous);
    }
}
