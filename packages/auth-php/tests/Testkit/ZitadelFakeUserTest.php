<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Testkit;

use Nyholm\Psr7\Factory\Psr17Factory;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Jose\ZitadelJwt;
use Zitadel\Auth\Testkit\ZitadelFakeIssuer;

final class ZitadelFakeUserTest extends TestCase
{
    public function testGetsASignedTokenWithItsRoles(): void
    {
        $user = ZitadelFakeIssuer::create()->user('ada')->withRole(new ZitadelRole('admin'));
        $request = $user->request(new Psr17Factory(), 'GET', 'https://api.test/x');
        $claims = ZitadelJwt::parse(substr($request->getHeaderLine('Authorization'), 7))->claims;

        self::assertSame('ada', $claims->string('sub'));
        self::assertArrayHasKey('urn:zitadel:iam:org:project:roles', $claims->all());
    }

    public function testCountsAsAPerson(): void
    {
        $token = ZitadelFakeIssuer::create()->user('ada')->token('api');

        $principal = new \Zitadel\Auth\Dialect\ZitadelV4Dialect()->principal(ZitadelJwt::parse($token->reveal())->claims);

        self::assertSame(\Zitadel\Auth\Dialect\ZitadelPrincipalKind::User, $principal->kind);
    }

    public function testCarriesASessionWithTeamRolesAndScopes(): void
    {
        $user = \Zitadel\Auth\Testkit\ZitadelFakeIssuer::create()->user('ada')
            ->inTeam(new \Zitadel\Auth\Identifier\ZitadelTeamId('acme'))
            ->withRole(new \Zitadel\Auth\Identifier\ZitadelRole('admin'))
            ->withScope(new \Zitadel\Auth\Identifier\ZitadelScope('invoices'));
        $factory = new \Nyholm\Psr7\Factory\Psr17Factory();
        $session = $user->request($factory, 'GET', 'https://api.test/')->getAttribute(\Zitadel\Auth\Session\ZitadelUserSession::class);

        self::assertInstanceOf(\Zitadel\Auth\Session\ZitadelUserSession::class, $session);
        $principal = $session->principal(new \Zitadel\Auth\Dialect\ZitadelV4Dialect());
        self::assertSame('acme', $principal->team?->value);
        self::assertTrue($principal->hasRole(new \Zitadel\Auth\Identifier\ZitadelRole('admin')));
        self::assertTrue($principal->hasScope(new \Zitadel\Auth\Identifier\ZitadelScope('invoices')));
    }

    public function testAServiceHasATokenAndNoSession(): void
    {
        $user = \Zitadel\Auth\Testkit\ZitadelFakeIssuer::create()->user('job')->asService();
        $request = $user->request(new \Nyholm\Psr7\Factory\Psr17Factory(), 'GET', 'https://api.test/');
        $claims = \Zitadel\Auth\Jose\ZitadelJwt::parse($user->token('https://api.test/')->reveal())->claims;

        self::assertNull($request->getAttribute(\Zitadel\Auth\Session\ZitadelUserSession::class));
        self::assertStringStartsWith('Bearer ', $request->getHeaderLine('Authorization'));
        self::assertSame('job', $claims->string('client_id'));
        self::assertNull($claims->get('auth_time'));
    }
}
