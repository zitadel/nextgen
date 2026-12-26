<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Failure;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelAssuranceRequiredException;
use Zitadel\Auth\Failure\ZitadelErrorCode;

final class ZitadelAssuranceRequiredExceptionTest extends TestCase
{
    public function testCarriesItsCode(): void
    {
        $error = new ZitadelAssuranceRequiredException();

        self::assertSame(ZitadelErrorCode::AssuranceRequired, $error->errorCode);
        self::assertSame(false, $error->temporary);
    }
}
