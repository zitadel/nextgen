<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Grant;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Grant\ZitadelCodeGrant;

final class ZitadelCodeGrantTest extends TestCase
{
    public function testSendsCodeAndVerifier(): void
    {
        self::assertSame(
            ['grant_type' => 'authorization_code', 'code' => 'c', 'redirect_uri' => 'u', 'code_verifier' => 'v'],
            new ZitadelCodeGrant('c', 'u', 'v')->parameters(),
        );
    }
}
