<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Testkit;

use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Permission\ZitadelDeciderInterface;
use Zitadel\Auth\Permission\ZitadelQuestion;
use Zitadel\Auth\Permission\ZitadelRoleDecider;
use Zitadel\Auth\Testkit\ZitadelDeciderContract;

final class ZitadelDeciderContractTest extends ZitadelDeciderContract
{
    #[\Override]
    protected function createDecider(): ZitadelDeciderInterface
    {
        return new ZitadelRoleDecider();
    }

    #[\Override]
    protected function createQuestions(): array
    {
        $user = new ZitadelPrincipal(ZitadelPrincipalKind::User, new ZitadelUserId('u'), new ZitadelClaims([]), roles: ['a' => []]);

        return [new ZitadelQuestion($user, new ZitadelRole('a')), new ZitadelQuestion($user, new ZitadelRole('b'))];
    }
}
