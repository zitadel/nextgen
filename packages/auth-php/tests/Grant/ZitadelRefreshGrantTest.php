<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Grant;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Credential\ZitadelRefreshToken;
use Zitadel\Auth\Grant\ZitadelRefreshGrant;

final class ZitadelRefreshGrantTest extends TestCase
{
    public function testSendsTheRefreshToken(): void
    {
        self::assertSame(
            ['grant_type' => 'refresh_token', 'refresh_token' => 'r'],
            new ZitadelRefreshGrant(new ZitadelRefreshToken('r'))->parameters(),
        );
    }
}
