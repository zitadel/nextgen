<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Tests\Port;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Symfony\Port\ZitadelLazyDecider;
use Zitadel\Auth\Symfony\Tests\Fixtures;
use Zitadel\Auth\ZitadelAuth;

final class ZitadelLazyDeciderTest extends TestCase
{
    public function testBuildsTheDeciderAtTheFirstQuestion(): void
    {
        $built = 0;
        $decider = new ZitadelLazyDecider(static function () use (&$built): ZitadelAuth {
            $built++;

            return Fixtures::auth(['client_secret' => 's']);
        }, 'https://pdp.example.com');
        self::assertSame(0, $built);

        $decider->decide([]);
        $decider->decide([]);

        self::assertSame(1, $built);
    }
}
