<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Testkit;

use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Testkit\ZitadelTokenSourceContract;
use Zitadel\Auth\Token\ZitadelTokenSourceInterface;

final class ZitadelTokenSourceContractTest extends ZitadelTokenSourceContract
{
    #[\Override]
    protected function createSource(): ZitadelTokenSourceInterface
    {
        return new class implements ZitadelTokenSourceInterface {
            #[\Override]
            public function token(): ZitadelAccessToken
            {
                return new ZitadelAccessToken('token');
            }
        };
    }
}
