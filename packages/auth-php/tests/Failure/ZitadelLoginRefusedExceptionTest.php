<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Failure;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelLoginRefusedException;

final class ZitadelLoginRefusedExceptionTest extends TestCase
{
    public function testCarriesItsCode(): void
    {
        $error = new ZitadelLoginRefusedException();

        self::assertSame(ZitadelErrorCode::LoginRefused, $error->errorCode);
        self::assertSame(false, $error->temporary);
    }
}
