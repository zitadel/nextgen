<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Guard;

use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Guard\ZitadelActorGuard;
use Zitadel\Auth\Guard\ZitadelProceed;
use Zitadel\Auth\Guard\ZitadelRefuse;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Jose\ZitadelClaims;

final class ZitadelActorGuardTest extends TestCase
{
    public function testRefusesAnActingPerson(): void
    {
        $guard = new ZitadelActorGuard();

        self::assertInstanceOf(ZitadelProceed::class, $guard->decide(new ServerRequest('GET', '/')->withAttribute(ZitadelPrincipal::class, new ZitadelPrincipal(ZitadelPrincipalKind::User, new ZitadelUserId('u'), new ZitadelClaims([])))));
        self::assertInstanceOf(ZitadelRefuse::class, $guard->decide(new ServerRequest('GET', '/')->withAttribute(ZitadelPrincipal::class, new ZitadelPrincipal(ZitadelPrincipalKind::User, new ZitadelUserId('u'), new ZitadelClaims([]), actor: new ZitadelUserId('support')))));
        self::assertInstanceOf(ZitadelRefuse::class, $guard->decide(new ServerRequest('GET', '/')));
    }
}
