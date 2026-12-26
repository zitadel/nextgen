<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Internal;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Internal\Base64Url;

final class Base64UrlTest extends TestCase
{
    public function testRoundTripsWithoutPadding(): void
    {
        self::assertSame('-_8', Base64Url::encode("\xfb\xff"));
        self::assertSame("\xfb\xff", Base64Url::decode('-_8'));
        self::assertNull(Base64Url::decode('a+b='));
        self::assertNull(Base64Url::decode('abcde'));
    }
}
