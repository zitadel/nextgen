<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Authorize;

use PHPUnit\Framework\TestCase;
use Random\Engine\Secure;
use Zitadel\Auth\Authorize\ZitadelAuthorizeAnswer;
use Zitadel\Auth\Authorize\ZitadelAuthorizeRequest;
use Zitadel\Auth\Authorize\ZitadelStateStep;
use Zitadel\Auth\Failure\ZitadelCallbackInvalidException;
use Zitadel\Auth\Identifier\ZitadelIssuer;

final class ZitadelStateStepTest extends TestCase
{
    public function testMakesStateAndNonceAndChecksTheState(): void
    {
        $step = new ZitadelStateStep(new Secure());
        $request = $step->prepare(new ZitadelAuthorizeRequest());
        self::assertNotSame($request->state, $request->nonce);

        $this->expectException(ZitadelCallbackInvalidException::class);
        $step->accept(new ZitadelAuthorizeAnswer(['state' => 'other'], (string) $request->state, new ZitadelIssuer('https://a.test')));
    }
}
