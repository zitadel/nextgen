<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Dialect;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Dialect\ZitadelExpectation;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelIssuer;

final class ZitadelExpectationTest extends TestCase
{
    public function testExpectsAnAccessTokenByDefault(): void
    {
        $want = new ZitadelExpectation(new ZitadelIssuer('https://a.test'), [new ZitadelAudience('api')]);

        self::assertSame('at+jwt', $want->tokenType);
    }
}
