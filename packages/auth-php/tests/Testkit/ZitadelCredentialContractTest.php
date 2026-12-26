<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Testkit;

use Zitadel\Auth\Credential\ZitadelCredentialInterface;
use Zitadel\Auth\Credential\ZitadelPublicCredential;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Testkit\ZitadelCredentialContract;

final class ZitadelCredentialContractTest extends ZitadelCredentialContract
{
    #[\Override]
    protected function createCredential(): ZitadelCredentialInterface
    {
        return new ZitadelPublicCredential(new ZitadelClientId('app'));
    }
}
