<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Failure;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelPermissionMissingException;

final class ZitadelPermissionMissingExceptionTest extends TestCase
{
    public function testCarriesItsCode(): void
    {
        $error = new ZitadelPermissionMissingException();

        self::assertSame(ZitadelErrorCode::PermissionMissing, $error->errorCode);
        self::assertSame(false, $error->temporary);
    }
}
