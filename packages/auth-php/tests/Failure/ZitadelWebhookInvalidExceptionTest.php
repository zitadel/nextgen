<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Failure;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelWebhookInvalidException;

final class ZitadelWebhookInvalidExceptionTest extends TestCase
{
    public function testCarriesItsCode(): void
    {
        $error = new ZitadelWebhookInvalidException();

        self::assertSame(ZitadelErrorCode::WebhookInvalid, $error->errorCode);
        self::assertSame(false, $error->temporary);
    }
}
