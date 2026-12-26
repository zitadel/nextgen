<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Guard;

use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Guard\ZitadelActorGuard;
use Zitadel\Auth\Guard\ZitadelAllGuards;
use Zitadel\Auth\Guard\ZitadelProceed;
use Zitadel\Auth\Guard\ZitadelRefuse;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Internal\RefuseAll;
use Zitadel\Auth\Jose\ZitadelClaims;

final class ZitadelAllGuardsTest extends TestCase
{
    public function testNeedsEveryGuardAndFailsClosedWhenEmpty(): void
    {
        $request = new ServerRequest('GET', '/')->withAttribute(ZitadelPrincipal::class, new ZitadelPrincipal(ZitadelPrincipalKind::User, new ZitadelUserId('u'), new ZitadelClaims([])));

        self::assertInstanceOf(ZitadelProceed::class, new ZitadelAllGuards(new ZitadelActorGuard())->decide($request));
        self::assertInstanceOf(ZitadelRefuse::class, new ZitadelAllGuards(new ZitadelActorGuard(), new RefuseAll())->decide($request));
        self::assertInstanceOf(ZitadelRefuse::class, new ZitadelAllGuards()->decide($request));
    }
}
