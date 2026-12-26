<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Authorize;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Authorize\ZitadelAuthorizeRequest;

final class ZitadelAuthorizeRequestTest extends TestCase
{
    public function testEveryWitherReturnsANewValue(): void
    {
        $empty = new ZitadelAuthorizeRequest();
        $full = $empty->withParameter('a', 'b')->withState('s')->withNonce('n')->withVerifier('v');

        self::assertSame([], $empty->parameters);
        self::assertSame([['a' => 'b'], 's', 'n', 'v'], [$full->parameters, $full->state, $full->nonce, $full->verifier]);
    }
}
