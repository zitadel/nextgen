<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Dialect;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Dialect\ZitadelV4Dialect;
use Zitadel\Auth\Dialect\ZitadelV5Dialect;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Tests\Vectors;

final class ZitadelPrincipalTest extends TestCase
{
    public function testChecksRolesInATeamAndHidesTheToken(): void
    {
        $principal = new ZitadelPrincipal(
            ZitadelPrincipalKind::User,
            new ZitadelUserId('u'),
            new ZitadelClaims([]),
            roles: ['admin' => ['acme']],
            scopes: [new ZitadelScope('read')],
        )->withToken(new ZitadelAccessToken('secret-token'));

        self::assertTrue($principal->hasRole(new ZitadelRole('admin')));
        self::assertTrue($principal->hasRole(new ZitadelRole('admin'), new ZitadelTeamId('acme')));
        self::assertFalse($principal->hasRole(new ZitadelRole('admin'), new ZitadelTeamId('other')));
        self::assertSame([], $principal->roles(new ZitadelTeamId('other')));
        self::assertTrue($principal->hasScope(new ZitadelScope('read')));
        self::assertStringNotContainsString('secret-token', (string) json_encode($principal) . print_r($principal, true));
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function shared(): iterable
    {
        return Vectors::cases('roles');
    }

    /** @param array<string, mixed> $case */
    #[DataProvider('shared')]
    public function testReadsTheSharedVectors(array $case): void
    {
        $dialect = $case['dialect'] === 'v4' ? new ZitadelV4Dialect() : new ZitadelV5Dialect();
        $principal = $dialect->principal(new ZitadelClaims(Json::map($case['claims']) ?? []));
        $roles = [];
        foreach (Json::map($case['roles']) ?? [] as $role => $teams) {
            $roles[$role] = Json::strings($teams);
            self::assertTrue($principal->hasRole(new ZitadelRole($role), new ZitadelTeamId($roles[$role][0] ?? 'x')), $role);
        }

        self::assertSame($case['kind'], $principal->kind->value);
        self::assertSame($case['team'], $principal->team->value ?? '');
        self::assertSame(array_keys($roles), array_map(static fn(ZitadelRole $r): string => $r->value, $principal->roles()));
    }
}
