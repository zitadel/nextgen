<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Testkit;

use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Mcp\ZitadelFixedRegistration;
use Zitadel\Auth\Mcp\ZitadelRegistrationInterface;
use Zitadel\Auth\Metadata\ZitadelServerMetadata;
use Zitadel\Auth\Testkit\ZitadelRegistrationContract;

final class ZitadelRegistrationContractTest extends ZitadelRegistrationContract
{
    #[\Override]
    protected function createRegistration(): ZitadelRegistrationInterface
    {
        return new ZitadelFixedRegistration(new ZitadelIssuer('https://login.test'), new ZitadelClientId('app'));
    }

    #[\Override]
    protected function createServer(): ZitadelServerMetadata
    {
        return ZitadelServerMetadata::fromArray(new ZitadelIssuer('https://login.test'), ['issuer' => 'https://login.test']);
    }
}
