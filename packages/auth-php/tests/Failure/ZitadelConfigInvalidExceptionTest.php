<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Failure;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelErrorCode;

final class ZitadelConfigInvalidExceptionTest extends TestCase
{
    public function testCarriesItsCode(): void
    {
        $error = new ZitadelConfigInvalidException('issuer', 'is missing');

        self::assertSame(ZitadelErrorCode::ConfigInvalid, $error->errorCode);
        self::assertSame(false, $error->temporary);
        self::assertSame('issuer', $error->field);
        self::assertSame('Invalid configuration "issuer": is missing', $error->getMessage());
    }
}
