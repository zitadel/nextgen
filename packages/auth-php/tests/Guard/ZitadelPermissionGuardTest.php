<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Guard;

use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Guard\ZitadelPermissionGuard;
use Zitadel\Auth\Guard\ZitadelProceed;
use Zitadel\Auth\Guard\ZitadelRefuse;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Permission\ZitadelScopeDecider;

final class ZitadelPermissionGuardTest extends TestCase
{
    public function testNeedsTheScope(): void
    {
        $guard = new ZitadelPermissionGuard(new ZitadelScopeDecider(), new ZitadelScope('read'));
        $held = $guard->decide(new ServerRequest('GET', '/')->withAttribute(ZitadelPrincipal::class, new ZitadelPrincipal(ZitadelPrincipalKind::User, new ZitadelUserId('u'), new ZitadelClaims([]), scopes: [new ZitadelScope('read')])));
        $missing = $guard->decide(new ServerRequest('GET', '/')->withAttribute(ZitadelPrincipal::class, new ZitadelPrincipal(ZitadelPrincipalKind::User, new ZitadelUserId('u'), new ZitadelClaims([]))));

        self::assertInstanceOf(ZitadelProceed::class, $held);
        self::assertInstanceOf(ZitadelRefuse::class, $missing);
        self::assertSame(403, $missing->status);
        self::assertSame('Bearer error="insufficient_scope", scope="read"', $missing->challenge?->toHeader());
    }
}
