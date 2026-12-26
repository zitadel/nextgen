<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Failure;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;

final class ZitadelServerUnavailableExceptionTest extends TestCase
{
    public function testCarriesItsCode(): void
    {
        $error = new ZitadelServerUnavailableException();

        self::assertSame(ZitadelErrorCode::ServerUnavailable, $error->errorCode);
        self::assertSame(true, $error->temporary);
    }
}
