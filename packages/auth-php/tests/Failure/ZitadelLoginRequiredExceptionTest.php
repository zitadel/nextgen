<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Failure;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelLoginRequiredException;

final class ZitadelLoginRequiredExceptionTest extends TestCase
{
    public function testCarriesItsCode(): void
    {
        $error = new ZitadelLoginRequiredException();

        self::assertSame(ZitadelErrorCode::LoginRequired, $error->errorCode);
        self::assertSame(false, $error->temporary);
        self::assertNull($error->loginUrl);
        $url = new \Uri\Rfc3986\Uri('https://app.example.com/auth/login');
        self::assertSame($url, new ZitadelLoginRequiredException($url)->loginUrl);
    }
}
