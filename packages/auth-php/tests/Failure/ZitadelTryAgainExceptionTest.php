<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Failure;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelTryAgainException;

final class ZitadelTryAgainExceptionTest extends TestCase
{
    public function testCarriesItsCode(): void
    {
        $error = new ZitadelTryAgainException();

        self::assertSame(ZitadelErrorCode::TryAgain, $error->errorCode);
        self::assertSame(true, $error->temporary);
    }
}
