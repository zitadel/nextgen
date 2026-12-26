<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Logout;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Logout\ZitadelLogoutStartOptions;

final class ZitadelLogoutStartOptionsTest extends TestCase
{
    public function testKeepsTokensByDefault(): void
    {
        self::assertFalse(new ZitadelLogoutStartOptions()->revokeTokens);
    }
}
