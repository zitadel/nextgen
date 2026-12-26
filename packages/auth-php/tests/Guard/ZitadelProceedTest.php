<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Guard;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Guard\ZitadelProceed;

final class ZitadelProceedTest extends TestCase
{
    public function testCarriesNothingByDefault(): void
    {
        $proceed = new ZitadelProceed();

        self::assertNull($proceed->principal);
        self::assertSame([], $proceed->cookies);
    }
}
