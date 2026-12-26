<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Grant;

use Zitadel\Auth\Credential\ZitadelRefreshToken;
use Zitadel\Auth\Grant\ZitadelRevocation;
use Zitadel\Auth\Tests\AuthTestCase;

final class ZitadelRevocationTest extends AuthTestCase
{
    public function testPostsTheToken(): void
    {
        new ZitadelRevocation($this->auth()->tokenClient)->revoke(new ZitadelRefreshToken('r'));

        self::assertSame(['token' => 'r'], $this->issuer->lastForm());
    }
}
