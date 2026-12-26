<?php

declare(strict_types=1);

namespace Zitadel\Auth\Failure;

/**
 * The marker of every exception of this library.
 */
interface ZitadelAuthExceptionInterface extends \Throwable
{
    /** Why the call failed. */
    public ZitadelErrorCode $errorCode { get; }

    /** True when the same call can work later. */
    public bool $temporary { get; }
}
