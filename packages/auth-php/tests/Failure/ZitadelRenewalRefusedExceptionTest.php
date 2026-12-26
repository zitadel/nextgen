<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Failure;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelRenewalRefusedException;

final class ZitadelRenewalRefusedExceptionTest extends TestCase
{
    public function testCarriesItsCode(): void
    {
        $error = new ZitadelRenewalRefusedException();

        self::assertSame(ZitadelErrorCode::RenewalRefused, $error->errorCode);
        self::assertSame(false, $error->temporary);
    }
}
