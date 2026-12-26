<?php

declare(strict_types=1);

namespace Zitadel\Auth\Failure;

/**
 * The signature or time of a webhook is wrong.
 */
final class ZitadelWebhookInvalidException extends ZitadelAuthException
{
    #[\Override]
    public ZitadelErrorCode $errorCode {
        get => ZitadelErrorCode::WebhookInvalid;
    }
}
