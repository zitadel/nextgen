<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Authorize;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\Authorize\ZitadelAssuranceStep;
use Zitadel\Auth\Authorize\ZitadelAuthorizeRequest;

final class ZitadelAssuranceStepTest extends TestCase
{
    public function testAsksForTheStrength(): void
    {
        $request = new ZitadelAssuranceStep(new ZitadelAssurance(mfa: true, maxAge: new \DateInterval('PT60S')))->prepare(new ZitadelAuthorizeRequest());

        self::assertSame(['acr_values' => 'mfa', 'max_age' => '60'], $request->parameters);
    }
}
