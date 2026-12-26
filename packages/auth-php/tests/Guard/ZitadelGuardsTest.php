<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Guard;

use Zitadel\Auth\Guard\ZitadelPermissionGuard;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Permission\ZitadelAction;
use Zitadel\Auth\Tests\AuthTestCase;

final class ZitadelGuardsTest extends AuthTestCase
{
    public function testRefusesAnActionWithoutADecider(): void
    {
        $guards = $this->auth()->guards;

        self::assertInstanceOf(\Zitadel\Auth\Internal\RefuseAll::class, $guards->can(new ZitadelAction('a')));
        self::assertInstanceOf(ZitadelPermissionGuard::class, $guards->role(new ZitadelRole('admin')));
    }
}
