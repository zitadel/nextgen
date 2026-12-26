<?php

declare(strict_types=1);

namespace Zitadel\Auth\Failure;

/**
 * The base of the errors after which the same call can work later.
 */
abstract class ZitadelTemporaryException extends ZitadelAuthException
{
    #[\Override]
    public bool $temporary {
        get => true;
    }
}
