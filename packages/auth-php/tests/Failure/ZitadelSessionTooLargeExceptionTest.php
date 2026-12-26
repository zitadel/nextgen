<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Failure;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelSessionTooLargeException;

final class ZitadelSessionTooLargeExceptionTest extends TestCase
{
    public function testCarriesItsCode(): void
    {
        $error = new ZitadelSessionTooLargeException();

        self::assertSame(ZitadelErrorCode::SessionTooLarge, $error->errorCode);
        self::assertSame(false, $error->temporary);
    }
}
