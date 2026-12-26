<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Testkit;

use Nyholm\Psr7\ServerRequest;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Guard\ZitadelGuardInterface;
use Zitadel\Auth\Internal\RefuseAll;
use Zitadel\Auth\Testkit\ZitadelGuardContract;

final class ZitadelGuardContractTest extends ZitadelGuardContract
{
    #[\Override]
    protected function createGuard(): ZitadelGuardInterface
    {
        return new RefuseAll();
    }

    #[\Override]
    protected function createRequest(): ServerRequestInterface
    {
        return new ServerRequest('GET', 'https://app.example.com/private');
    }
}
