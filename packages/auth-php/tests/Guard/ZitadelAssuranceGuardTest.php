<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Guard;

use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Guard\ZitadelAssuranceGuard;
use Zitadel\Auth\Guard\ZitadelProceed;
use Zitadel\Auth\Guard\ZitadelRefuse;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Testkit\ZitadelFixedClock;

final class ZitadelAssuranceGuardTest extends TestCase
{
    public function testAsksForAStrongerLogin(): void
    {
        $guard = new ZitadelAssuranceGuard(new ZitadelAssurance(mfa: true, maxAge: new \DateInterval('PT60S')), new ZitadelFixedClock(100));
        $strong = $guard->decide(new ServerRequest('GET', '/')->withAttribute(ZitadelPrincipal::class, new ZitadelPrincipal(ZitadelPrincipalKind::User, new ZitadelUserId('u'), new ZitadelClaims([]), amr: ['mfa'], authTime: 90)));
        $weak = $guard->decide(new ServerRequest('GET', '/')->withAttribute(ZitadelPrincipal::class, new ZitadelPrincipal(ZitadelPrincipalKind::User, new ZitadelUserId('u'), new ZitadelClaims([]), amr: ['pwd'], authTime: 90)));

        self::assertInstanceOf(ZitadelProceed::class, $strong);
        self::assertInstanceOf(ZitadelRefuse::class, $weak);
        self::assertSame(
            'Bearer error="insufficient_user_authentication", acr_values="mfa", max_age="60"',
            $weak->challenge?->toHeader(),
        );
    }
}
