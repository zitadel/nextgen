<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Guard;

use Zitadel\Auth\Dialect\ZitadelExpectation;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Guard\ZitadelProceed;
use Zitadel\Auth\Guard\ZitadelRefuse;
use Zitadel\Auth\Guard\ZitadelRejectGuard;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Tests\AuthTestCase;

final class ZitadelRejectGuardTest extends AuthTestCase
{
    public function testAnswers401WithoutASessionAndStartsNoLogin(): void
    {
        $result = $this->auth()->guards->reject()->decide($this->request());

        self::assertInstanceOf(ZitadelRefuse::class, $result);
        self::assertSame(401, $result->status);
    }

    public function testAcceptsAServiceToken(): void
    {
        $now = $this->clock->now()->getTimestamp();
        $expectation = new ZitadelExpectation($this->issuer->issuer, [new ZitadelAudience('api')]);
        $guard = $this->auth()->guards->reject([ZitadelPrincipalKind::Service], $expectation);
        $token = $this->issuer->sign(['aud' => 'api', 'sub' => 'svc', 'client_id' => 'svc'], $now);

        $result = $guard->decide($this->request()->withHeader('Authorization', 'Bearer ' . $token));

        self::assertInstanceOf(ZitadelProceed::class, $result);
    }

    public function testNeedsAnExpectationForServices(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelRejectGuard($this->auth()->verifiers->local(), [ZitadelPrincipalKind::Service]);
    }
}
