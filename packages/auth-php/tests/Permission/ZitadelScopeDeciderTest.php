<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Permission;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Permission\ZitadelQuestion;
use Zitadel\Auth\Permission\ZitadelScopeDecider;

final class ZitadelScopeDeciderTest extends TestCase
{
    public function testAnswersOnlyItsOwnSubject(): void
    {
        $principal = new ZitadelPrincipal(ZitadelPrincipalKind::User, new ZitadelUserId('u'), new ZitadelClaims([]), scopes: [new ZitadelScope('admin')]);
        $answers = new ZitadelScopeDecider()->decide([
            new ZitadelQuestion($principal, new ZitadelScope('admin')),
            new ZitadelQuestion($principal, new ZitadelScope('other')),
            new ZitadelQuestion($principal, new ZitadelRole('admin')),
        ]);

        self::assertSame([true, false, false], array_column($answers, 'allowed'));
    }
}
