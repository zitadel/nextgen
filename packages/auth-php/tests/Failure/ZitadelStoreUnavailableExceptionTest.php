<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Failure;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;

final class ZitadelStoreUnavailableExceptionTest extends TestCase
{
    public function testCarriesItsCode(): void
    {
        $error = new ZitadelStoreUnavailableException();

        self::assertSame(ZitadelErrorCode::StoreUnavailable, $error->errorCode);
        self::assertSame(true, $error->temporary);
    }
}
