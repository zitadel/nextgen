<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Testkit;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Testkit\ZitadelFixedRandom;

final class ZitadelFixedRandomTest extends TestCase
{
    public function testRepeatsForTheSameSeed(): void
    {
        $random = new ZitadelFixedRandom('a');
        $first = $random->generate();

        self::assertSame($first, new ZitadelFixedRandom('a')->generate());
        self::assertNotSame($first, $random->generate());
    }
}
