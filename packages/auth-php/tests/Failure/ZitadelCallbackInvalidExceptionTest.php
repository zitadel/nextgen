<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Failure;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelCallbackInvalidException;
use Zitadel\Auth\Failure\ZitadelErrorCode;

final class ZitadelCallbackInvalidExceptionTest extends TestCase
{
    public function testCarriesItsCode(): void
    {
        $error = new ZitadelCallbackInvalidException();

        self::assertSame(ZitadelErrorCode::CallbackInvalid, $error->errorCode);
        self::assertSame(false, $error->temporary);
    }
}
