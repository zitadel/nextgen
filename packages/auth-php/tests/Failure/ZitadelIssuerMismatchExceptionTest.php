<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Failure;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelIssuerMismatchException;

final class ZitadelIssuerMismatchExceptionTest extends TestCase
{
    public function testCarriesItsCode(): void
    {
        $error = new ZitadelIssuerMismatchException();

        self::assertSame(ZitadelErrorCode::IssuerMismatch, $error->errorCode);
        self::assertSame(false, $error->temporary);
    }
}
