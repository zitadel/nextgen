<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Tests\Security;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Symfony\Component\HttpFoundation\Request;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Permission\ZitadelObjectRef;
use Zitadel\Auth\Symfony\Security\ZitadelPermissions;
use Zitadel\Auth\Symfony\Tests\Fixtures;

final class ZitadelPermissionsTest extends TestCase
{
    /** @return iterable<string, array{string, mixed, int|null}> */
    public static function questions(): iterable
    {
        yield 'role' => ['zitadel.role:admin', null, null];
        yield 'role asked by access_control' => ['zitadel.role:admin', new Request(), null];
        yield 'role in the team' => ['zitadel.role:admin', 'acme', null];
        yield 'role in the team object' => ['zitadel.role:admin', new ZitadelTeamId('acme'), null];
        yield 'role in another team' => ['zitadel.role:admin', 'other', 403];
        yield 'role with a wrong subject' => ['zitadel.role:admin', new \stdClass(), 403];
        yield 'missing role' => ['zitadel.role:owner', null, 403];
        yield 'scope' => ['zitadel.scope:orders:read', null, null];
        yield 'missing scope' => ['zitadel.scope:orders:write', null, 403];
        yield 'mfa' => ['zitadel.mfa', null, 401];
        yield 'named assurance' => ['zitadel.step_up:strong', null, 401];
        yield 'no actor' => ['zitadel.no_actor', null, null];
    }

    #[DataProvider('questions')]
    public function testJudges(string $attribute, mixed $subject, ?int $status): void
    {
        $permissions = new ZitadelPermissions(Fixtures::auth(), ['strong' => ['mfa' => true]]);

        $refusal = $permissions->refusal(Fixtures::principal(['admin' => ['acme']], ['orders:read']), $attribute, $subject);

        self::assertSame($status, $refusal?->status);
    }

    public function testRefusesAnActionWithoutADecider(): void
    {
        $this->expectException(\Zitadel\Auth\Failure\ZitadelConfigInvalidException::class);

        new ZitadelPermissions(Fixtures::auth())->refusal(Fixtures::principal(), 'zitadel.action:orders.refund', new ZitadelObjectRef('order', '1'));
    }

    public function testRefusesAnActingEmployee(): void
    {
        $refusal = new ZitadelPermissions(Fixtures::auth())->refusal(Fixtures::principal(actor: 'support'), 'zitadel.no_actor');

        self::assertSame(403, $refusal?->status);
    }

    public function testRefusesAnUnknownPermission(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelPermissions(Fixtures::auth())->refusal(Fixtures::principal(), 'zitadel.rol:admin');
    }

    public function testRefusesAnUnknownAssurance(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelPermissions(Fixtures::auth())->refusal(Fixtures::principal(), 'zitadel.step_up:none');
    }
}
