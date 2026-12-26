<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Failure;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelProofInvalidException;

final class ZitadelProofInvalidExceptionTest extends TestCase
{
    public function testCarriesItsCode(): void
    {
        $error = new ZitadelProofInvalidException();

        self::assertSame(ZitadelErrorCode::ProofInvalid, $error->errorCode);
        self::assertSame(false, $error->temporary);
    }
}
