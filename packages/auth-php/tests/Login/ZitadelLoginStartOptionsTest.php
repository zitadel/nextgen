<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Login;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Login\ZitadelLoginStartOptions;

final class ZitadelLoginStartOptionsTest extends TestCase
{
    public function testAsksForNothingByDefault(): void
    {
        $options = new ZitadelLoginStartOptions();

        self::assertNull($options->returnTo);
        self::assertSame([], $options->scopes);
    }
}
