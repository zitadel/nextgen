<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Failure;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelTemporaryException;
use Zitadel\Auth\Failure\ZitadelTryAgainException;

final class ZitadelTemporaryExceptionTest extends TestCase
{
    public function testIsCaughtAsAnAuthExceptionAndIsTemporary(): void
    {
        $error = new ZitadelTryAgainException();

        self::assertInstanceOf(ZitadelTemporaryException::class, $error);
        self::assertInstanceOf(ZitadelAuthException::class, $error);
        self::assertTrue($error->temporary);
    }
}
