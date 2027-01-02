<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Internal;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Internal\PrincipalClaims;
use Zitadel\Auth\Jose\ZitadelClaims;

final class PrincipalClaimsTest extends TestCase
{
    public function testTellsAPersonFromAService(): void
    {
        $person = PrincipalClaims::principal(new ZitadelClaims(['sub' => 'u', 'auth_time' => 1, 'scope' => 'a b', 'act' => ['sub' => 'support']]), null, []);
        $service = PrincipalClaims::principal(new ZitadelClaims(['sub' => 'app', 'client_id' => 'app', 'amr' => ['pwd']]), null, []);

        self::assertSame(ZitadelPrincipalKind::User, $person->kind);
        self::assertSame('support', $person->actor?->value);
        self::assertCount(2, $person->scopes);
        self::assertSame(ZitadelPrincipalKind::Service, $service->kind);
    }

    public function testRefusesATokenWithoutSubject(): void
    {
        $this->expectException(ZitadelTokenInvalidException::class);

        PrincipalClaims::principal(new ZitadelClaims([]), null, []);
    }

    public function testADelegationMarksAPersonOnlyWhenItCounts(): void
    {
        $claims = new ZitadelClaims(['sub' => 'u', 'client_id' => 'app', 'delegation_id' => 'd1']);

        self::assertSame(ZitadelPrincipalKind::Service, PrincipalClaims::principal($claims, null, [])->kind);
        self::assertSame(ZitadelPrincipalKind::User, PrincipalClaims::principal($claims, null, [], delegation: true)->kind);
    }

    /** @param array<string, mixed> $claims */
    #[DataProvider('clients')]
    public function testReadsTheClientOfAV4Token(array $claims, ZitadelPrincipalKind $kind): void
    {
        self::assertSame($kind, PrincipalClaims::principal(new ZitadelClaims($claims), null, [], true)->kind);
    }

    /** @return iterable<string, array{array<string, mixed>, ZitadelPrincipalKind}> */
    public static function clients(): iterable
    {
        yield 'application in the audience' => [['sub' => 'u', 'client_id' => 'app', 'aud' => ['app']], ZitadelPrincipalKind::User];
        yield 'account name of a machine' => [
            ['sub' => '1', 'client_id' => 'job', 'username' => 'job', 'amr' => ['pwd']],
            ZitadelPrincipalKind::Service,
        ];
        yield 'session with a username equal to the client' => [
            ['sub' => '1', 'client_id' => 'ada', 'username' => 'ada', 'sid' => 's'],
            ZitadelPrincipalKind::User,
        ];
    }
}
