<?php

declare(strict_types=1);

namespace Zitadel\Auth\Testkit;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Dialect\ZitadelDialectInterface;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Identifier\ZitadelIdpId;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Jose\ZitadelClaims;

/**
 * The rules of a dialect.
 *
 * Extend this class and return your implementation from the factory.
 */
abstract class ZitadelDialectContract extends TestCase
{
    abstract protected function createDialect(): ZitadelDialectInterface;

    public function testReadsTheSubject(): void
    {
        $principal = $this->createDialect()->principal(new ZitadelClaims(['sub' => 'user-1']));

        self::assertSame('user-1', $principal->id->value);
        self::assertSame([], $principal->scopes);
    }

    public function testRefusesClaimsWithoutASubject(): void
    {
        $this->expectException(ZitadelTokenInvalidException::class);

        $this->createDialect()->principal(new ZitadelClaims([]));
    }

    public function testGivesEachScopeOnce(): void
    {
        $scopes = $this->createDialect()->scopes(new ZitadelTeamId('team'), new ZitadelIdpId('idp'), []);
        $values = array_map(static fn(\Stringable $scope): string => (string) $scope, $scopes);

        self::assertSame(array_values(array_unique($values)), $values);
    }
}
