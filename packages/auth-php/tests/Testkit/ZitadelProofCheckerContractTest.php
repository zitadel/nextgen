<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Testkit;

use Nyholm\Psr7\ServerRequest;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Proof\ZitadelHttpSignatureChecker;
use Zitadel\Auth\Proof\ZitadelProofCheckerInterface;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Testkit\ZitadelProofCheckerContract;

final class ZitadelProofCheckerContractTest extends ZitadelProofCheckerContract
{
    #[\Override]
    protected function createChecker(): ZitadelProofCheckerInterface
    {
        return new ZitadelHttpSignatureChecker([], new ZitadelFixedClock());
    }

    #[\Override]
    protected function createRequest(): ServerRequestInterface
    {
        return new ServerRequest('POST', 'https://api.test/a');
    }
}
