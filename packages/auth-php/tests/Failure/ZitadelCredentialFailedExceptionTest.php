<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Failure;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelCredentialFailedException;
use Zitadel\Auth\Failure\ZitadelErrorCode;

final class ZitadelCredentialFailedExceptionTest extends TestCase
{
    public function testCarriesItsCode(): void
    {
        $error = new ZitadelCredentialFailedException();

        self::assertSame(ZitadelErrorCode::CredentialFailed, $error->errorCode);
        self::assertSame(true, $error->temporary);
    }
}
