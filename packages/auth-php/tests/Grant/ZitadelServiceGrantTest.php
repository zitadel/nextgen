<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Grant;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Grant\ZitadelServiceGrant;
use Zitadel\Auth\Identifier\ZitadelScope;

final class ZitadelServiceGrantTest extends TestCase
{
    public function testAsksForClientCredentials(): void
    {
        self::assertSame(
            ['grant_type' => 'client_credentials', 'scope' => 'a'],
            new ZitadelServiceGrant([new ZitadelScope('a')])->parameters(),
        );
    }
}
