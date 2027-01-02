<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Dialect;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\Attributes\TestWith;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Dialect\ZitadelExpectation;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Dialect\ZitadelV4Dialect;
use Zitadel\Auth\Dialect\ZitadelV5Dialect;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelIdpId;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Identifier\ZitadelProjectId;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Jose\ZitadelJwt;
use Zitadel\Auth\Testkit\ZitadelFakeIssuer;

final class DialectTest extends TestCase
{
    private const array ROLES = [
        [
            'name' => 'v4 user',
            'dialect' => 'v4',
            'claims' => [
                'sub' => '1',
                'client_id' => '2@shop',
                'amr' => [
                    'pwd',
                ],
                'urn:zitadel:iam:user:resourceowner:id' => 'acme',
                'urn:zitadel:iam:org:project:roles' => [
                    'admin' => [
                        'acme' => 'acme.example.com',
                    ],
                    'reader' => [
                        'other' => 'other.example.com',
                    ],
                ],
            ],
            'kind' => 'user',
            'team' => 'acme',
            'roles' => [
                'admin' => [
                    'acme',
                ],
                'reader' => [
                    'other',
                ],
            ],
        ],
        [
            'name' => 'v4 token without login claims',
            'dialect' => 'v4',
            'claims' => [
                'sub' => '1',
                'client_id' => '2@shop',
            ],
            'kind' => 'service',
            'team' => '',
            'roles' => [],
        ],
        [
            'name' => 'v4 introspected machine',
            'dialect' => 'v4',
            'claims' => [
                'sub' => '3',
                'client_id' => 'job',
                'username' => 'job',
                'amr' => [
                    'pwd',
                ],
                'auth_time' => 1700000000,
            ],
            'kind' => 'service',
            'team' => '',
            'roles' => [],
        ],
        [
            'name' => 'client credentials',
            'dialect' => 'v4',
            'claims' => [
                'sub' => 'job',
                'client_id' => 'job',
                'amr' => [
                    'pwd',
                ],
            ],
            'kind' => 'service',
            'team' => '',
            'roles' => [],
        ],
        [
            'name' => 'v4 signed token of a person',
            'dialect' => 'v4',
            'claims' => [
                'sub' => '1',
                'client_id' => '2',
                'aud' => [
                    '9',
                    '2',
                    '7',
                ],
            ],
            'kind' => 'user',
            'team' => '',
            'roles' => [],
        ],
        [
            'name' => 'v4 signed token of a machine',
            'dialect' => 'v4',
            'claims' => [
                'sub' => '3',
                'client_id' => 'job',
                'aud' => [
                    '7',
                ],
            ],
            'kind' => 'service',
            'team' => '',
            'roles' => [],
        ],
        [
            'name' => 'v4 personal access token',
            'dialect' => 'v4',
            'claims' => [
                'sub' => '405716508086960131',
                'aud' => [
                    '405716530299404291',
                    '405716530249072643',
                ],
            ],
            'kind' => 'service',
            'team' => '',
            'roles' => [],
        ],
        [
            'name' => 'v4 jwt-bearer machine',
            'dialect' => 'v4',
            'claims' => [
                'sub' => '405716508086960131',
                'client_id' => 'api-user',
                'username' => 'api-user',
                'aud' => [
                    '405716530249072643',
                ],
                'auth_time' => 1798321896,
            ],
            'kind' => 'service',
            'team' => '',
            'roles' => [],
        ],
        [
            'name' => 'v5 user with roles',
            'dialect' => 'v5',
            'claims' => [
                'sub' => 'u1',
                'client_id' => 'app',
                'sid' => 'z1',
                'team_id' => 'acme',
                'roles' => [
                    'admin',
                    'reader',
                ],
            ],
            'kind' => 'user',
            'team' => 'acme',
            'roles' => [
                'admin' => [
                    'acme',
                ],
                'reader' => [
                    'acme',
                ],
            ],
        ],
        [
            'name' => 'v5 service',
            'dialect' => 'v5',
            'claims' => [
                'sub' => 'svc',
                'client_id' => 'svc',
                'team_id' => 'acme',
                'roles' => [
                    'writer',
                ],
            ],
            'kind' => 'service',
            'team' => 'acme',
            'roles' => [
                'writer' => [
                    'acme',
                ],
            ],
        ],
        [
            'name' => 'v5 signed token of a person with its client in the audience',
            'dialect' => 'v5',
            'claims' => [
                'sub' => 'ada',
                'client_id' => 'job',
                'aud' => [
                    'job',
                ],
            ],
            'kind' => 'user',
            'team' => '',
            'roles' => [],
        ],
    ];

    /** @param \Closure(self): void $case */
    #[DataProvider('v4Cases')]
    public function testV4Principal(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function v4Cases(): iterable
    {
        yield 'a user' => [static function (self $t): void {
            $principal = self::v4();
            self::assertSame(ZitadelPrincipalKind::User, $principal->kind);
        }];
        yield 'the team' => [static function (self $t): void {
            $principal = self::v4();
            self::assertSame('t1', $principal->team?->value);
        }];
        yield 'a scope' => [static function (self $t): void {
            $principal = self::v4();
            self::assertTrue($principal->hasScope(new ZitadelScope('b')));
        }];
        yield 'the actor' => [static function (self $t): void {
            $principal = self::v4();
            self::assertSame('support', $principal->actor?->value);
        }];
        yield 'a role in its team' => [static function (self $t): void {
            $principal = self::v4();
            self::assertTrue($principal->hasRole(new ZitadelRole('admin'), new ZitadelTeamId('t1')));
        }];
        yield 'a role in any team' => [static function (self $t): void {
            $principal = self::v4();
            self::assertTrue($principal->hasRole(new ZitadelRole('admin')));
        }];
        yield 'a role of a team that is not active' => [static function (self $t): void {
            $principal = new ZitadelPrincipal(
                ZitadelPrincipalKind::User,
                new ZitadelUserId('ada'),
                new ZitadelClaims([]),
                team: new ZitadelTeamId('other'),
                roles: ['admin' => ['acme']],
            );
            self::assertTrue($principal->hasRole(new ZitadelRole('admin')));
        }];
        yield 'a role of the team made active' => [static function (self $t): void {
            $principal = new ZitadelPrincipal(
                ZitadelPrincipalKind::User,
                new ZitadelUserId('ada'),
                new ZitadelClaims([]),
                roles: ['admin' => ['t2']],
            )->withTeam(new ZitadelTeamId('t2'));
            self::assertTrue($principal->hasRole(new ZitadelRole('admin'), $principal->team));
        }];
        yield 'no role in another team' => [static function (self $t): void {
            $principal = self::v4();
            self::assertFalse($principal->hasRole(new ZitadelRole('admin'), new ZitadelTeamId('t2')));
        }];
        yield 'no role of another project' => [static function (self $t): void {
            $principal = self::v4();
            self::assertFalse($principal->hasRole(new ZitadelRole('owner')));
        }];
        yield 'no roles in another team' => [static function (self $t): void {
            $principal = self::v4();
            self::assertSame([], $principal->roles(new ZitadelTeamId('t2')));
        }];
        yield 'never prints the token' => [static function (self $t): void {
            $principal = self::v4();
            self::assertStringNotContainsString('secret-token', json_encode($principal) . print_r($principal, true));
        }];
        yield 'the kinds' => [static function (self $t): void {
            self::assertSame(['user', 'service'], array_column(ZitadelPrincipalKind::cases(), 'value'));
        }];
    }

    /** @param array<string, mixed> $claims */
    #[TestWith([['sub' => 'job', 'client_id' => 'job', 'auth_time' => 1]], 'a login time')]
    #[TestWith([['sub' => '123', 'client_id' => 'job']], 'no login time')]
    #[TestWith([[]], 'no claims')]
    public function testServiceIsNeverTakenForAUser(array $claims): void
    {
        if ($claims === []) {
            $this->expectException(ZitadelTokenInvalidException::class);
        }

        self::assertSame(ZitadelPrincipalKind::Service, new ZitadelV4Dialect()->principal(new ZitadelClaims($claims))->kind);
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('scopeCases')]
    public function testScopes(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function scopeCases(): iterable
    {
        yield 'v4 team' => [static function (self $t): void {
            $scopes = array_map(strval(...), new ZitadelV4Dialect()->scopes(new ZitadelTeamId('acme'), new ZitadelIdpId('entra'), [new ZitadelProjectId('7')]));
            self::assertContains('urn:zitadel:iam:org:id:acme', $scopes);
        }];
        yield 'v4 identity provider' => [static function (self $t): void {
            $scopes = array_map(strval(...), new ZitadelV4Dialect()->scopes(new ZitadelTeamId('acme'), new ZitadelIdpId('entra'), [new ZitadelProjectId('7')]));
            self::assertContains('urn:zitadel:iam:org:idp:id:entra', $scopes);
        }];
        yield 'v4 project audience' => [static function (self $t): void {
            $scopes = array_map(strval(...), new ZitadelV4Dialect()->scopes(new ZitadelTeamId('acme'), new ZitadelIdpId('entra'), [new ZitadelProjectId('7')]));
            self::assertContains('urn:zitadel:iam:org:project:id:7:aud', $scopes);
        }];
        yield 'v5 nothing' => [static function (self $t): void {
            self::assertSame([], new ZitadelV5Dialect()->scopes(null, null, []));
        }];
        yield 'v5 team and identity provider' => [static function (self $t): void {
            self::assertSame(['team:t', 'idp:i'], array_map(strval(...), new ZitadelV5Dialect()->scopes(new ZitadelTeamId('t'), new ZitadelIdpId('i'), [])));
        }];
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('v5Cases')]
    public function testV5Principal(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function v5Cases(): iterable
    {
        yield 'a role in its team' => [static function (self $t): void {
            $principal = new ZitadelV5Dialect()->principal(new ZitadelClaims(['sub' => 'u', 'sid' => 's', 'team_id' => 't', 'roles' => ['admin']]));
            self::assertTrue($principal->hasRole(new ZitadelRole('admin'), new ZitadelTeamId('t')));
        }];
        yield 'a user' => [static function (self $t): void {
            $principal = new ZitadelV5Dialect()->principal(new ZitadelClaims(['sub' => 'u', 'sid' => 's', 'team_id' => 't', 'roles' => ['admin']]));
            self::assertSame(ZitadelPrincipalKind::User, $principal->kind);
        }];
    }

    /** @param array<string, mixed>|null $claims */
    #[TestWith([['iss' => 'https://i.test', 'aud' => 'a'], true], 'the audience')]
    #[TestWith([['iss' => 'https://i.test', 'aud' => ['x', 'a']], true], 'one of the audiences')]
    #[TestWith([['iss' => 'https://i.test', 'aud' => 'a/'], false], 'another audience')]
    #[TestWith([['iss' => 'https://i.test/', 'aud' => 'a'], false], 'another issuer')]
    #[TestWith([['iss' => 'https://i.test'], false], 'no audience')]
    #[TestWith([null, true], 'the access token type')]
    #[TestWith([null, false], 'no audiences are refused')]
    public function testExpectation(?array $claims, bool $ok): void
    {
        $issuer = new ZitadelIssuer('https://i.test');
        if ($claims === null && !$ok) {
            $this->expectException(ZitadelConfigInvalidException::class);
            // @phpstan-ignore argument.type
            new ZitadelExpectation($issuer, []);
        }
        $want = new ZitadelExpectation($issuer, [new ZitadelAudience('a')]);
        if ($claims === null) {
            self::assertNull($want->tokenType);

            return;
        }
        $jwt = ZitadelJwt::parse(ZitadelFakeIssuer::create()->sign($claims, 1000));
        if (!$ok) {
            $this->expectException(ZitadelTokenInvalidException::class);
        }
        $jwt->validate($want->issuer, $want->audiences, 1000, $want->tokenType);
        $this->addToAssertionCount(1);
    }

    /** @param array<string, mixed> $claims */
    #[TestWith([['sub' => '1', 'client_id' => '2', 'aud' => ['9', '2', '7']], ZitadelPrincipalKind::User], 'person')]
    #[TestWith([['sub' => '3', 'client_id' => 'job', 'aud' => ['7']], ZitadelPrincipalKind::Service], 'machine')]
    #[TestWith([['sub' => '1', 'client_id' => '2'], ZitadelPrincipalKind::Service], 'no audience')]
    #[TestWith([['sub' => 'job', 'client_id' => 'job', 'aud' => ['job']], ZitadelPrincipalKind::Service], 'own name is the sub')]
    #[TestWith([['sub' => '1', 'aud' => ['7']], ZitadelPrincipalKind::Service], 'no client_id, no login')]
    public function testASignedV4TokenIsAUserOnlyWithTheApplicationInItsAudience(array $claims, ZitadelPrincipalKind $kind): void
    {
        self::assertSame($kind, new ZitadelV4Dialect()->principal(new ZitadelClaims($claims))->kind);
    }

    /** @param array<string, mixed> $claims */
    #[TestWith([['sub' => '3', 'client_id' => 'job', 'username' => 'job', 'amr' => ['pwd'], 'auth_time' => 1_700_000_000], ZitadelPrincipalKind::Service], 'a machine')]
    #[TestWith([['sub' => '1', 'client_id' => '2@shop', 'username' => 'ada', 'amr' => ['pwd'], 'auth_time' => 1_700_000_000], ZitadelPrincipalKind::User], 'a person')]
    #[TestWith([['sub' => '1', 'client_id' => 'ada', 'username' => 'ada', 'sid' => 's', 'amr' => ['pwd'], 'auth_time' => 1_700_000_000], ZitadelPrincipalKind::User], 'a session')]
    #[TestWith([['sub' => 'job', 'client_id' => 'job', 'sid' => 's', 'amr' => ['pwd'], 'auth_time' => 1_700_000_000], ZitadelPrincipalKind::Service], 'a subject with a session')]
    public function testAnIntrospectedMachineIsNotAUser(array $claims, ZitadelPrincipalKind $kind): void
    {
        self::assertSame($kind, new ZitadelV4Dialect()->principal(new ZitadelClaims($claims))->kind);
    }

    /** @param array<string, mixed> $claims */
    #[TestWith([['sub' => 'u', 'client_id' => 'app', 'aud' => ['app']], ZitadelPrincipalKind::User], 'the client in its own audience')]
    #[TestWith([['sub' => 'u', 'client_id' => 'app', 'aud' => ['other']], ZitadelPrincipalKind::Service], 'the client in another audience')]
    #[TestWith([['sub' => 'u', 'client_id' => '', 'aud' => ['']], ZitadelPrincipalKind::Service], 'an empty client and audience')]
    #[TestWith([['sub' => 'u', 'aud' => ['u']], ZitadelPrincipalKind::Service], 'no client')]
    #[TestWith([['sub' => 'u', 'client_id' => 'app', 'delegation_id' => 'd1'], ZitadelPrincipalKind::User], 'a delegation')]
    #[TestWith([['sub' => 'u', 'client_id' => 'app', 'delegation_id' => ''], ZitadelPrincipalKind::Service], 'an empty delegation')]
    #[TestWith([['sub' => 'job', 'client_id' => 'job', 'aud' => ['job']], ZitadelPrincipalKind::Service], 'a machine in its own audience')]
    #[TestWith([['sub' => 'job', 'client_id' => 'job', 'delegation_id' => 'd1'], ZitadelPrincipalKind::Service], 'a machine with a delegation')]
    public function testNextgenMarksAPersonByItsAudienceOrItsDelegation(array $claims, ZitadelPrincipalKind $kind): void
    {
        self::assertSame($kind, new ZitadelV5Dialect()->principal(new ZitadelClaims($claims))->kind);
    }

    public function testV4IgnoresTheDelegation(): void
    {
        $principal = new ZitadelV4Dialect()->principal(new ZitadelClaims(['sub' => 'u', 'client_id' => 'app', 'delegation_id' => 'd1']));

        self::assertSame(ZitadelPrincipalKind::Service, $principal->kind);
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function shared(): iterable
    {
        foreach (self::ROLES as $case) {
            yield $case['name'] => [$case];
        }
    }

    /** @param array<string, mixed> $case */
    #[DataProvider('shared')]
    public function testRoleVectors(array $case): void
    {
        $dialect = $case['dialect'] === 'v5' ? new ZitadelV5Dialect() : new ZitadelV4Dialect();
        $principal = $dialect->principal(new ZitadelClaims(Json::map($case['claims']) ?? []));
        $teams = [];
        foreach (Json::map($case['roles']) ?? [] as $role => $held) {
            foreach (Json::strings($held) as $team) {
                $teams[$team][] = $role;
                self::assertTrue($principal->hasRole(new ZitadelRole($role), new ZitadelTeamId($team)), $role);
            }
        }

        self::assertSame($case['kind'], $principal->kind->value);
        self::assertSame($case['team'], $principal->team->value ?? '');
        foreach ($teams as $team => $roles) {
            sort($roles);
            self::assertSame($roles, array_map(strval(...), $principal->roles(new ZitadelTeamId($team))));
        }
        self::assertSame(array_keys(Json::map($case['roles']) ?? []), array_map(strval(...), $principal->roles()));
    }

    private static function v4(): \Zitadel\Auth\Dialect\ZitadelPrincipal
    {
        return new ZitadelV4Dialect()->principal(new ZitadelClaims([
            'sub' => 'u', 'client_id' => 'app', 'auth_time' => 1, 'scope' => 'a b',
            'act' => ['sub' => 'support'], 'urn:zitadel:iam:user:resourceowner:id' => 't1',
            'urn:zitadel:iam:org:project:roles' => ['admin' => ['t1' => 'x.com']],
            'urn:zitadel:iam:org:project:999:roles' => ['owner' => ['t1' => 'x.com']],
        ]))->withToken(new ZitadelAccessToken('secret-token'));
    }
}
