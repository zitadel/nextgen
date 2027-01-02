<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Testkit;

use Nyholm\Psr7\Request;
use PHPUnit\Framework\Attributes\DataProvider;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Dialect\ZitadelV4Dialect;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelServerSessionId;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Jose\ZitadelJwt;
use Zitadel\Auth\Jose\ZitadelStandardAlgorithms;
use Zitadel\Auth\Testkit\ZitadelFakeIssuer;
use Zitadel\Auth\Testkit\ZitadelScriptedTransport;
use Zitadel\Auth\Tests\AuthTestCase;

final class IssuerTest extends AuthTestCase
{
    #[DataProvider('tokens')]
    public function testSignsUserServiceAndLogoutTokens(string $kind, string $claim, string $want): void
    {
        $api = 'https://api.example.com';
        $token = match ($kind) {
            'service' => $this->issuer->user('job')->asService()->token($api)->reveal(),
            'logout' => $this->issuer->logoutToken(new ZitadelUserId('ada'), new ZitadelServerSessionId('sid')),
            default => $this->issuer->user('ada')->token($api)->reveal(),
        };
        $claims = ZitadelJwt::parse($token)->claims;

        self::assertSame($want, $claims->string($claim));
        self::assertSame($this->issuer->issuer->value, $claims->string('iss'));
        if ($kind === 'person') {
            self::assertSame(ZitadelPrincipalKind::User, new ZitadelV4Dialect()->principal($claims)->kind);
        }
    }

    public function testTokensOfAnIssuerWithTheSystemClockAreLive(): void
    {
        $token = ZitadelFakeIssuer::create()->user('ada')->token('https://api.example.com')->reveal();
        $exp = ZitadelJwt::parse($token)->claims->time('exp');

        self::assertNotNull($exp);
        self::assertGreaterThan(time(), $exp);
    }

    public function testBuildsALogoutTokenForAUserThatLoggedIn(): void
    {
        $token = $this->issuer->logoutToken(new ZitadelUserId('grace'));

        self::assertSame('grace', ZitadelJwt::parse($token)->claims->string('sub'));
    }

    public function testSignsTokensThatItsOwnKeysVerify(): void
    {
        $token = $this->issuer->user('ada')->token('https://api.example.com')->reveal();
        $jwt = ZitadelJwt::parse($token);

        $algorithm = ZitadelStandardAlgorithms::named($jwt->algorithm()) ?? self::fail('The token has no known algorithm.');
        $jwt->verify($this->issuer->signer->publicKey(), [$algorithm]);

        self::assertSame($this->issuer->issuer->value, $jwt->claims->string('iss'));
        self::assertSame(404, $this->issuer->sendRequest(new Request('GET', $this->issuer->issuer->value . '/nothing'))->getStatusCode());
    }

    public function testAnswersThroughABrokenTransport(): void
    {
        $transport = new ZitadelScriptedTransport($this->issuer);
        $discovery = new Request('GET', $this->issuer->issuer->value . '/.well-known/openid-configuration');
        $transport->failNext(1);
        try {
            $transport->sendRequest($discovery);
            self::fail('the scripted call was not broken');
        } catch (\Psr\Http\Client\ClientExceptionInterface) {
        }

        self::assertSame(200, $transport->sendRequest($discovery)->getStatusCode());
    }

    /** @return iterable<string, array{string, string, string}> */
    public static function tokens(): iterable
    {
        yield 'user' => ['user', 'sub', 'ada'];
        yield 'service' => ['service', 'sub', 'job'];
        yield 'logout' => ['logout', 'sid', 'sid'];
        yield 'a user counts as a person' => ['person', 'sub', 'ada'];
    }

    #[DataProvider('transportAndIssuerCases')]
    public function testTransportAndIssuer(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function transportAndIssuerCases(): iterable
    {
        yield 'the next call fails' => [static function (self $t): void {
            $transport = new ZitadelScriptedTransport($t->issuer);
            $discovery = new Request('GET', $t->issuer->issuer->value . '/.well-known/openid-configuration');
            $transport->failNext(1);
            $t->expectException(\Psr\Http\Client\ClientExceptionInterface::class);
            $transport->sendRequest($discovery);
        }];
        yield 'a token names the user and roles' => [static function (self $t): void {
            $token = $t->issuer->user('ada')->withRole(new ZitadelRole('admin'))->token('https://api')->reveal();
            $claims = ZitadelJwt::parse($token)->claims;
            self::assertSame('ada', $claims->string('sub'));
            self::assertArrayHasKey('urn:zitadel:iam:org:project:roles', $claims->all());
        }];
        yield 'a token names the team and the roles of Nextgen' => [static function (self $t): void {
            $token = $t->issuer->user('ada')->inTeam(new ZitadelTeamId('acme'))->withRole(new ZitadelRole('admin'))->token('https://api')->reveal();
            $claims = ZitadelJwt::parse($token)->claims;

            self::assertSame('acme', $claims->string('team_id'));
            self::assertSame(['admin'], $claims->strings('roles'));
        }];
        yield 'a set answer and the last form' => [static function (self $t): void {
            $t->issuer->answer('/token', ['a' => 1], 400);
            self::assertSame(400, $t->issuer->sendRequest(new Request('POST', 'https://issuer.example.com/token', body: 'x=1'))->getStatusCode());
            self::assertSame(['x' => '1'], $t->issuer->lastForm());
        }];
        yield 'an unknown address' => [static function (self $t): void {
            self::assertSame(404, $t->issuer->sendRequest(new Request('GET', 'https://issuer.example.com/nope'))->getStatusCode());
        }];
    }
}
