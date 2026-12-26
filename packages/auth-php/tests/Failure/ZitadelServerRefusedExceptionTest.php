<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Failure;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;

final class ZitadelServerRefusedExceptionTest extends TestCase
{
    public function testCarriesItsCode(): void
    {
        $error = new ZitadelServerRefusedException();

        self::assertSame(ZitadelErrorCode::ServerRefused, $error->errorCode);
        self::assertSame(false, $error->temporary);
    }
}
