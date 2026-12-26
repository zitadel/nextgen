<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Proof;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Proof\ZitadelReplayGuard;

final class ZitadelReplayGuardTest extends TestCase
{
    public function testAcceptsAValueOnce(): void
    {
        $guard = new ZitadelReplayGuard(new ZitadelMemoryCache());

        self::assertTrue($guard->first('k', 'v', 60));
        self::assertFalse($guard->first('k', 'v', 60));
        self::assertTrue($guard->first('other', 'v', 60));
    }
}
