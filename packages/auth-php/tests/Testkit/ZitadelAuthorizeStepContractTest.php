<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Testkit;

use Zitadel\Auth\Authorize\ZitadelAuthorizeStepInterface;
use Zitadel\Auth\Authorize\ZitadelPkceStep;
use Zitadel\Auth\Testkit\ZitadelAuthorizeStepContract;

final class ZitadelAuthorizeStepContractTest extends ZitadelAuthorizeStepContract
{
    #[\Override]
    protected function createStep(): ZitadelAuthorizeStepInterface
    {
        return new ZitadelPkceStep(new \Random\Engine\Secure());
    }
}
