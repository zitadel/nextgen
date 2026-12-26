<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Failure;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelIssuerNotAllowedException;

final class ZitadelIssuerNotAllowedExceptionTest extends TestCase
{
    public function testCarriesItsCode(): void
    {
        $error = new ZitadelIssuerNotAllowedException();

        self::assertSame(ZitadelErrorCode::IssuerNotAllowed, $error->errorCode);
        self::assertSame(false, $error->temporary);
    }
}
