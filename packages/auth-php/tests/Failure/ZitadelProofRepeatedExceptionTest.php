<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Failure;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelProofRepeatedException;

final class ZitadelProofRepeatedExceptionTest extends TestCase
{
    public function testCarriesItsCode(): void
    {
        $error = new ZitadelProofRepeatedException();

        self::assertSame(ZitadelErrorCode::ProofRepeated, $error->errorCode);
        self::assertSame(false, $error->temporary);
    }
}
