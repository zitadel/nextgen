<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Dialect;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Dialect\ZitadelV5Dialect;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Jose\ZitadelClaims;

final class ZitadelV5DialectTest extends TestCase
{
    public function testBuildsScopesAndReadsClaims(): void
    {
        $dialect = new ZitadelV5Dialect();
        $principal = $dialect->principal(new ZitadelClaims(['sub' => 'u', 'team_id' => 't', 'roles' => ['admin']]));

        self::assertSame([], $dialect->scopes(null, null, []));
        self::assertSame(['team:t', 'idp:i'], array_map(strval(...), $dialect->scopes(new ZitadelTeamId('t'), new \Zitadel\Auth\Identifier\ZitadelIdpId('i'), [])));
        self::assertTrue($principal->hasRole(new ZitadelRole('admin'), new ZitadelTeamId('t')));
    }
}
