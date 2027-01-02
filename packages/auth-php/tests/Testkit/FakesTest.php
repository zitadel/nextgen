<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Testkit;

use Nyholm\Psr7\Factory\Psr17Factory;
use Nyholm\Psr7\Request;
use Nyholm\Psr7\Response;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Psr\Http\Client\ClientExceptionInterface;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Jose\ZitadelJwt;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Testkit\ZitadelFakeIssuer;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Testkit\ZitadelFixedRandom;
use Zitadel\Auth\Testkit\ZitadelScriptedTransport;

final class FakesTest extends TestCase
{
    public function testMovesOnlyOnAdvance(): void
    {
        $clock = new ZitadelFixedClock(10);
        $first = $clock->now();
        $clock->advance(60);
        self::assertSame(10, $first->getTimestamp());
    }

    public function testMovesTheClock(): void
    {
        $clock = new ZitadelFixedClock(10);
        $clock->advance(60);
        self::assertSame(70, $clock->now()->getTimestamp());
    }

    public function testAdvanceByAnInterval(): void
    {
        $clock = new ZitadelFixedClock(10);
        $clock->advance(new \DateInterval('PT1S'));
        self::assertSame(11, $clock->now()->getTimestamp());
    }

    public function testRandomBytesRepeat(): void
    {
        self::assertSame('aba', new \Random\Randomizer(new ZitadelFixedRandom('ab'))->getBytes(3));
    }

    public function testTheSameSeedGivesTheSame(): void
    {
        self::assertSame(new ZitadelFixedRandom('a')->generate(), new ZitadelFixedRandom('a')->generate());
    }

    public function testBreaksTheNextCallsAndRepeatsKnownBytes(): void
    {
        $transport = new ZitadelScriptedTransport(static fn(): Response => new Response(204));
        $request = new Request('GET', 'https://a.test');
        $transport->failNext(1);
        try {
            $transport->sendRequest($request);
            self::fail('the scripted call was not broken');
        } catch (ClientExceptionInterface) {
        }

        self::assertSame(204, $transport->sendRequest($request)->getStatusCode());
        self::assertSame('aba', new \Random\Randomizer(new ZitadelFixedRandom('ab'))->getBytes(3));
    }

    /**
     * @param non-empty-string $seed
     * @param int<1, max> $length
     */
    #[DataProvider('repeatsProvider')]
    public function testFixedRandomRepeats(string $seed, int $length, string $want): void
    {
        self::assertSame($want, new \Random\Randomizer(new ZitadelFixedRandom($seed))->getBytes($length));
    }

    /** @return iterable<string, array{string, int<1, max>, string}> */
    public static function repeatsProvider(): iterable
    {
        yield 'repeats the bytes' => ['ab', 5, 'ababa'];
        yield 'three bytes' => ['abc', 12, 'abcabcabcabc'];
    }

    public function testFailsAsAsked(): void
    {
        $transport = new ZitadelScriptedTransport(static fn(): Response => new Response(204));
        $request = new Request('GET', 'https://a.test');
        $transport->failNext(1);
        try {
            $transport->sendRequest($request);
            self::fail('the next call was not broken');
        } catch (ClientExceptionInterface) {
        }

        self::assertSame(204, $transport->sendRequest($request)->getStatusCode());
    }

    public function testTheCallAfterItWorks(): void
    {
        $transport = new ZitadelScriptedTransport(static fn(): Response => new Response(204));
        $request = new Request('GET', 'https://a.test');
        $transport->failNext(1);
        try {
            $transport->sendRequest($request);
        } catch (ClientExceptionInterface) {
        }
        self::assertSame(204, $transport->sendRequest($request)->getStatusCode());
    }

    public function testItKeepsEveryRequest(): void
    {
        $transport = new ZitadelScriptedTransport(static fn(): Response => new Response(204));
        $request = new Request('GET', 'https://a.test');
        $transport->failNext(1);
        try {
            $transport->sendRequest($request);
        } catch (ClientExceptionInterface) {
        }
        $transport->sendRequest($request);
        self::assertSame([$request, $request], $transport->requests);
    }

    public function testPutsTheUserInItsRequest(): void
    {
        $user = ZitadelFakeIssuer::create()->user('ada')
            ->inTeam(new ZitadelTeamId('acme'))
            ->withRole(new ZitadelRole('admin'))
            ->withScope(new ZitadelScope('invoices'))
            ->withMfa();
        $session = $user->request(new Psr17Factory(), 'GET', 'https://api.test/')->getAttribute(ZitadelUserSession::class);
        self::assertInstanceOf(ZitadelUserSession::class, $session);
        self::assertSame('ada', $session->userId->value);
    }

    public function testTheActiveTeam(): void
    {
        $user = ZitadelFakeIssuer::create()->user('ada')
            ->inTeam(new ZitadelTeamId('acme'))
            ->withRole(new ZitadelRole('admin'))
            ->withScope(new ZitadelScope('invoices'))
            ->withMfa();
        $session = $user->request(new Psr17Factory(), 'GET', 'https://api.test/')->getAttribute(ZitadelUserSession::class);
        self::assertInstanceOf(ZitadelUserSession::class, $session);
        self::assertSame('acme', $session->team?->value);
    }

    public function testASecondFactor(): void
    {
        $user = ZitadelFakeIssuer::create()->user('ada')
            ->inTeam(new ZitadelTeamId('acme'))
            ->withRole(new ZitadelRole('admin'))
            ->withScope(new ZitadelScope('invoices'))
            ->withMfa();
        $session = $user->request(new Psr17Factory(), 'GET', 'https://api.test/')->getAttribute(ZitadelUserSession::class);
        self::assertInstanceOf(ZitadelUserSession::class, $session);
        self::assertSame('mfa', $session->acr);
    }

    public function testTheTeamOfThePrincipal(): void
    {
        $user = ZitadelFakeIssuer::create()->user('ada')
            ->inTeam(new ZitadelTeamId('acme'))
            ->withRole(new ZitadelRole('admin'))
            ->withScope(new ZitadelScope('invoices'))
            ->withMfa();
        $session = $user->request(new Psr17Factory(), 'GET', 'https://api.test/')->getAttribute(ZitadelUserSession::class);
        self::assertInstanceOf(ZitadelUserSession::class, $session);
        $principal = $session->principal(new \Zitadel\Auth\Dialect\ZitadelV4Dialect());
        self::assertSame('acme', $principal->team?->value);
    }

    public function testTheRole(): void
    {
        $user = ZitadelFakeIssuer::create()->user('ada')
            ->inTeam(new ZitadelTeamId('acme'))
            ->withRole(new ZitadelRole('admin'))
            ->withScope(new ZitadelScope('invoices'))
            ->withMfa();
        $session = $user->request(new Psr17Factory(), 'GET', 'https://api.test/')->getAttribute(ZitadelUserSession::class);
        self::assertInstanceOf(ZitadelUserSession::class, $session);
        $principal = $session->principal(new \Zitadel\Auth\Dialect\ZitadelV4Dialect());
        self::assertTrue($principal->hasRole(new ZitadelRole('admin')));
    }

    public function testTheScope(): void
    {
        $user = ZitadelFakeIssuer::create()->user('ada')
            ->inTeam(new ZitadelTeamId('acme'))
            ->withRole(new ZitadelRole('admin'))
            ->withScope(new ZitadelScope('invoices'))
            ->withMfa();
        $session = $user->request(new Psr17Factory(), 'GET', 'https://api.test/')->getAttribute(ZitadelUserSession::class);
        self::assertInstanceOf(ZitadelUserSession::class, $session);
        $principal = $session->principal(new \Zitadel\Auth\Dialect\ZitadelV4Dialect());
        self::assertTrue($principal->hasScope(new ZitadelScope('invoices')));
    }

    public function testNoSession(): void
    {
        $user = ZitadelFakeIssuer::create()->user('robot')
            ->asService()
            ->withRole(new ZitadelRole('admin'))
            ->withScope(new ZitadelScope('orders:read'));
        $request = $user->request(new Psr17Factory(), 'GET', 'https://api.test/');
        self::assertNull($request->getAttribute(ZitadelUserSession::class));
    }

    public function testABearerToken(): void
    {
        $user = ZitadelFakeIssuer::create()->user('robot')
            ->asService()
            ->withRole(new ZitadelRole('admin'))
            ->withScope(new ZitadelScope('orders:read'));
        $request = $user->request(new Psr17Factory(), 'GET', 'https://api.test/');
        self::assertStringStartsWith('Bearer ', $request->getHeaderLine('Authorization'));
    }

    public function testItIsItsOwnClient(): void
    {
        $user = ZitadelFakeIssuer::create()->user('robot')
            ->asService()
            ->withRole(new ZitadelRole('admin'))
            ->withScope(new ZitadelScope('orders:read'));
        $claims = ZitadelJwt::parse($user->token('https://api.test/')->reveal())->claims;
        self::assertSame('robot', $claims->string('client_id'));
    }

    public function testNobodyLoggedIn(): void
    {
        $user = ZitadelFakeIssuer::create()->user('robot')
            ->asService()
            ->withRole(new ZitadelRole('admin'))
            ->withScope(new ZitadelScope('orders:read'));
        $claims = ZitadelJwt::parse($user->token('https://api.test/')->reveal())->claims;
        self::assertNull($claims->get('auth_time'));
    }

    public function testAServicePrincipal(): void
    {
        $user = ZitadelFakeIssuer::create()->user('robot')
            ->asService()
            ->withRole(new ZitadelRole('admin'))
            ->withScope(new ZitadelScope('orders:read'));
        $request = $user->request(new Psr17Factory(), 'GET', 'https://api.test/');
        $principal = $request->getAttribute(ZitadelPrincipal::class);
        self::assertInstanceOf(ZitadelPrincipal::class, $principal);
        self::assertSame(ZitadelPrincipalKind::Service, $principal->kind);
        self::assertSame('robot', $principal->id->value);
    }

    public function testTheScopeOfTheService(): void
    {
        $user = ZitadelFakeIssuer::create()->user('robot')
            ->asService()
            ->withRole(new ZitadelRole('admin'))
            ->withScope(new ZitadelScope('orders:read'));
        $request = $user->request(new Psr17Factory(), 'GET', 'https://api.test/');
        $principal = $request->getAttribute(ZitadelPrincipal::class);
        self::assertInstanceOf(ZitadelPrincipal::class, $principal);
        self::assertTrue($principal->hasScope(new ZitadelScope('orders:read')));
    }

    public function testTheRoleOfTheService(): void
    {
        $user = ZitadelFakeIssuer::create()->user('robot')
            ->asService()
            ->inTeam(new ZitadelTeamId('team-1'))
            ->withRole(new ZitadelRole('admin'))
            ->withScope(new ZitadelScope('orders:read'));
        $request = $user->request(new Psr17Factory(), 'GET', 'https://api.test/');
        $principal = $request->getAttribute(ZitadelPrincipal::class);
        self::assertInstanceOf(ZitadelPrincipal::class, $principal);
        self::assertTrue($principal->hasRole(new ZitadelRole('admin'), new ZitadelTeamId('team-1')));
    }

    public function testGivesAFakeUserASessionAndAToken(): void
    {
        $session = ZitadelFakeIssuer::create()->user('ada')
            ->withScope(new ZitadelScope('s'))
            ->request(new Psr17Factory(), 'GET', 'https://api.test/')
            ->getAttribute(ZitadelUserSession::class);
        self::assertInstanceOf(ZitadelUserSession::class, $session);
        self::assertSame('ada', $session->userId->value);

        $user = ZitadelFakeIssuer::create()->user('ada')->asService()->withScope(new ZitadelScope('s'));
        $claims = ZitadelJwt::parse($user->token('a')->reveal())->claims;

        self::assertSame('ada', $claims->string('sub'));
        self::assertSame('a', $claims->string('aud'));
        self::assertSame('ada', $claims->string('client_id'));
        self::assertSame('s', $claims->string('scope'));
    }

    public function testTheAddress(): void
    {
        $request = ZitadelFakeIssuer::create()->user('ada')->withMfa()->request(new Psr17Factory(), 'GET', 'https://api.test/x');
        self::assertSame('/x', $request->getUri()->getPath());
    }

    public function testATokenOfTheUser(): void
    {
        $request = ZitadelFakeIssuer::create()->user('ada')->withMfa()->request(new Psr17Factory(), 'GET', 'https://api.test/x');
        $claims = ZitadelJwt::parse(substr($request->getHeaderLine('Authorization'), 7))->claims;
        self::assertSame('ada', $claims->string('sub'));
    }

    public function testGivesTheRequestOfAUser(): void
    {
        $request = ZitadelFakeIssuer::create()->user('ada')->withMfa()->request(new Psr17Factory(), 'GET', 'https://api.test/x');
        $session = $request->getAttribute(ZitadelUserSession::class);
        self::assertInstanceOf(ZitadelUserSession::class, $session);
        self::assertSame('ada', $session->userId->value);
        self::assertSame('mfa', $session->acr);
    }
}
