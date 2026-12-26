<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Failure;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;

final class ZitadelTokenInvalidExceptionTest extends TestCase
{
    public function testCarriesItsCode(): void
    {
        $error = new ZitadelTokenInvalidException();

        self::assertSame(ZitadelErrorCode::TokenInvalid, $error->errorCode);
        self::assertSame(false, $error->temporary);
    }
}
