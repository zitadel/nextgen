<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Dialect\ZitadelV4Dialect;
use Zitadel\Auth\ZitadelAuthOptions;

final class ZitadelAuthOptionsTest extends TestCase
{
    public function testHasSafeDefaults(): void
    {
        $options = new ZitadelAuthOptions();

        self::assertInstanceOf(ZitadelV4Dialect::class, $options->dialect);
        self::assertNull($options->sessionSource);
    }
}
