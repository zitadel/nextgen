<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Dialect;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Dialect\ZitadelV4Dialect;
use Zitadel\Auth\Identifier\ZitadelProjectId;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Jose\ZitadelClaims;

final class ZitadelV4DialectTest extends TestCase
{
    public function testBuildsScopesAndReadsClaims(): void
    {
        $dialect = new ZitadelV4Dialect();
        $scopes = array_map(strval(...), $dialect->scopes(new ZitadelTeamId('o'), new \Zitadel\Auth\Identifier\ZitadelIdpId('idp'), [new ZitadelProjectId('p')]));
        $principal = $dialect->principal(new ZitadelClaims([
            'sub' => 'u',
            'urn:zitadel:iam:user:resourceowner:id' => 'o',
            'urn:zitadel:iam:org:project:roles' => ['admin' => ['o' => 'o.test']],
        ]));

        self::assertContains('urn:zitadel:iam:org:id:o', $scopes);
        self::assertContains('urn:zitadel:iam:org:idp:id:idp', $scopes);
        self::assertContains('urn:zitadel:iam:org:project:id:p:aud', $scopes);
        self::assertSame('o', $principal->team?->value);
        self::assertTrue($principal->hasRole(new ZitadelRole('admin'), new ZitadelTeamId('o')));
    }
}
