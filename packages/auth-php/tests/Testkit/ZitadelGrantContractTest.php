<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Testkit;

use Zitadel\Auth\Grant\ZitadelGrantInterface;
use Zitadel\Auth\Grant\ZitadelServiceGrant;
use Zitadel\Auth\Testkit\ZitadelGrantContract;

final class ZitadelGrantContractTest extends ZitadelGrantContract
{
    #[\Override]
    protected function createGrant(): ZitadelGrantInterface
    {
        return new ZitadelServiceGrant();
    }
}
