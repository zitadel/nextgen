<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Testkit;

use Zitadel\Auth\Dialect\ZitadelDialectInterface;
use Zitadel\Auth\Dialect\ZitadelV5Dialect;
use Zitadel\Auth\Testkit\ZitadelDialectContract;

final class ZitadelDialectContractTest extends ZitadelDialectContract
{
    #[\Override]
    protected function createDialect(): ZitadelDialectInterface
    {
        return new ZitadelV5Dialect();
    }
}
