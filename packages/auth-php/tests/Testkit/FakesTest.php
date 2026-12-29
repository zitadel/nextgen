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
    #[DataProvider('fixedClockMovesOnlyOnAdvanceCases')]
    public function testFixedClockMovesOnlyOnAdvance(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function fixedClockMovesOnlyOnAdvanceCases(): iterable
    {
        yield 'a read time stays' => [static function (): void {
            $clock = new ZitadelFixedClock(10);
            $first = $clock->now();
            $clock->advance(60);
            self::assertSame(10, $first->getTimestamp());
        }];
        yield 'advance moves it' => [static function (): void {
            $clock = new ZitadelFixedClock(10);
            $clock->advance(60);
            self::assertSame(70, $clock->now()->getTimestamp());
        }];
    }

    /**
     * @param non-empty-string $seed
     * @param int<1, max> $length
     */
    #[DataProvider('repeats')]
    public function testFixedRandomRepeats(string $seed, int $length, string $want): void
    {
        self::assertSame($want, new \Random\Randomizer(new ZitadelFixedRandom($seed))->getBytes($length));
    }

    /** @return iterable<string, array{string, int<1, max>, string}> */
    public static function repeats(): iterable
    {
        yield 'two bytes' => ['ab', 5, 'ababa'];
        yield 'three bytes' => ['abc', 12, 'abcabcabcabc'];
    }

    #[DataProvider('scriptedTransportFailsAsAskedCases')]
    public function testScriptedTransportFailsAsAsked(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function scriptedTransportFailsAsAskedCases(): iterable
    {
        yield 'the next call fails' => [static function (self $t): void {
            $transport = new ZitadelScriptedTransport(static fn(): Response => new Response(204));
            $request = new Request('GET', 'https://a.test');
            $transport->failNext(1);
            $t->expectException(ClientExceptionInterface::class);
            $transport->sendRequest($request);
        }];
        yield 'the call after it works' => [static function (self $t): void {
            $transport = new ZitadelScriptedTransport(static fn(): Response => new Response(204));
            $request = new Request('GET', 'https://a.test');
            $transport->failNext(1);
            try {
                $transport->sendRequest($request);
            } catch (ClientExceptionInterface) {
            }
            self::assertSame(204, $transport->sendRequest($request)->getStatusCode());
        }];
        yield 'it keeps every request' => [static function (self $t): void {
            $transport = new ZitadelScriptedTransport(static fn(): Response => new Response(204));
            $request = new Request('GET', 'https://a.test');
            $transport->failNext(1);
            try {
                $transport->sendRequest($request);
            } catch (ClientExceptionInterface) {
            }
            $transport->sendRequest($request);
            self::assertSame([$request, $request], $transport->requests);
        }];
    }

    #[DataProvider('fakeUserIsInTheContextOfItsRequestCases')]
    public function testFakeUserIsInTheContextOfItsRequest(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function fakeUserIsInTheContextOfItsRequestCases(): iterable
    {
        yield 'the session of the user' => [static function (): void {
            $user = ZitadelFakeIssuer::create()->user('ada')
                ->inTeam(new ZitadelTeamId('acme'))
                ->withRole(new ZitadelRole('admin'))
                ->withScope(new ZitadelScope('invoices'))
                ->withMfa();
            $session = $user->request(new Psr17Factory(), 'GET', 'https://api.test/')->getAttribute(ZitadelUserSession::class);
            self::assertInstanceOf(ZitadelUserSession::class, $session);
            self::assertSame('ada', $session->userId->value);
        }];
        yield 'the active team' => [static function (): void {
            $user = ZitadelFakeIssuer::create()->user('ada')
                ->inTeam(new ZitadelTeamId('acme'))
                ->withRole(new ZitadelRole('admin'))
                ->withScope(new ZitadelScope('invoices'))
                ->withMfa();
            $session = $user->request(new Psr17Factory(), 'GET', 'https://api.test/')->getAttribute(ZitadelUserSession::class);
            self::assertInstanceOf(ZitadelUserSession::class, $session);
            self::assertSame('acme', $session->team?->value);
        }];
        yield 'a second factor' => [static function (): void {
            $user = ZitadelFakeIssuer::create()->user('ada')
                ->inTeam(new ZitadelTeamId('acme'))
                ->withRole(new ZitadelRole('admin'))
                ->withScope(new ZitadelScope('invoices'))
                ->withMfa();
            $session = $user->request(new Psr17Factory(), 'GET', 'https://api.test/')->getAttribute(ZitadelUserSession::class);
            self::assertInstanceOf(ZitadelUserSession::class, $session);
            self::assertSame('mfa', $session->acr);
        }];
        yield 'the team of the principal' => [static function (): void {
            $user = ZitadelFakeIssuer::create()->user('ada')
                ->inTeam(new ZitadelTeamId('acme'))
                ->withRole(new ZitadelRole('admin'))
                ->withScope(new ZitadelScope('invoices'))
                ->withMfa();
            $session = $user->request(new Psr17Factory(), 'GET', 'https://api.test/')->getAttribute(ZitadelUserSession::class);
            self::assertInstanceOf(ZitadelUserSession::class, $session);
            $principal = $session->principal(new \Zitadel\Auth\Dialect\ZitadelV4Dialect());
            self::assertSame('acme', $principal->team?->value);
        }];
        yield 'the role' => [static function (): void {
            $user = ZitadelFakeIssuer::create()->user('ada')
                ->inTeam(new ZitadelTeamId('acme'))
                ->withRole(new ZitadelRole('admin'))
                ->withScope(new ZitadelScope('invoices'))
                ->withMfa();
            $session = $user->request(new Psr17Factory(), 'GET', 'https://api.test/')->getAttribute(ZitadelUserSession::class);
            self::assertInstanceOf(ZitadelUserSession::class, $session);
            $principal = $session->principal(new \Zitadel\Auth\Dialect\ZitadelV4Dialect());
            self::assertTrue($principal->hasRole(new ZitadelRole('admin')));
        }];
        yield 'the scope' => [static function (): void {
            $user = ZitadelFakeIssuer::create()->user('ada')
                ->inTeam(new ZitadelTeamId('acme'))
                ->withRole(new ZitadelRole('admin'))
                ->withScope(new ZitadelScope('invoices'))
                ->withMfa();
            $session = $user->request(new Psr17Factory(), 'GET', 'https://api.test/')->getAttribute(ZitadelUserSession::class);
            self::assertInstanceOf(ZitadelUserSession::class, $session);
            $principal = $session->principal(new \Zitadel\Auth\Dialect\ZitadelV4Dialect());
            self::assertTrue($principal->hasScope(new ZitadelScope('invoices')));
        }];
    }

    #[DataProvider('aServiceIsAPrincipalWithoutASessionCases')]
    public function testAServiceIsAPrincipalWithoutASession(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function aServiceIsAPrincipalWithoutASessionCases(): iterable
    {
        yield 'no session' => [static function (): void {
            $user = ZitadelFakeIssuer::create()->user('robot')
                ->asService()
                ->withRole(new ZitadelRole('admin'))
                ->withScope(new ZitadelScope('orders:read'));
            $request = $user->request(new Psr17Factory(), 'GET', 'https://api.test/');
            self::assertNull($request->getAttribute(ZitadelUserSession::class));
        }];
        yield 'a bearer token' => [static function (): void {
            $user = ZitadelFakeIssuer::create()->user('robot')
                ->asService()
                ->withRole(new ZitadelRole('admin'))
                ->withScope(new ZitadelScope('orders:read'));
            $request = $user->request(new Psr17Factory(), 'GET', 'https://api.test/');
            self::assertStringStartsWith('Bearer ', $request->getHeaderLine('Authorization'));
        }];
        yield 'it is its own client' => [static function (): void {
            $user = ZitadelFakeIssuer::create()->user('robot')
                ->asService()
                ->withRole(new ZitadelRole('admin'))
                ->withScope(new ZitadelScope('orders:read'));
            $request = $user->request(new Psr17Factory(), 'GET', 'https://api.test/');
            $claims = ZitadelJwt::parse($user->token('https://api.test/')->reveal())->claims;
            self::assertSame('robot', $claims->string('client_id'));
        }];
        yield 'nobody logged in' => [static function (): void {
            $user = ZitadelFakeIssuer::create()->user('robot')
                ->asService()
                ->withRole(new ZitadelRole('admin'))
                ->withScope(new ZitadelScope('orders:read'));
            $request = $user->request(new Psr17Factory(), 'GET', 'https://api.test/');
            $claims = ZitadelJwt::parse($user->token('https://api.test/')->reveal())->claims;
            self::assertNull($claims->get('auth_time'));
        }];
        yield 'a service principal' => [static function (): void {
            $user = ZitadelFakeIssuer::create()->user('robot')
                ->asService()
                ->withRole(new ZitadelRole('admin'))
                ->withScope(new ZitadelScope('orders:read'));
            $request = $user->request(new Psr17Factory(), 'GET', 'https://api.test/');
            $principal = $request->getAttribute(ZitadelPrincipal::class);
            self::assertInstanceOf(ZitadelPrincipal::class, $principal);
            self::assertSame(ZitadelPrincipalKind::Service, $principal->kind);
            self::assertSame('robot', $principal->id->value);
        }];
        yield 'the scope' => [static function (): void {
            $user = ZitadelFakeIssuer::create()->user('robot')
                ->asService()
                ->withRole(new ZitadelRole('admin'))
                ->withScope(new ZitadelScope('orders:read'));
            $request = $user->request(new Psr17Factory(), 'GET', 'https://api.test/');
            $principal = $request->getAttribute(ZitadelPrincipal::class);
            self::assertInstanceOf(ZitadelPrincipal::class, $principal);
            self::assertTrue($principal->hasScope(new ZitadelScope('orders:read')));
        }];
        yield 'the role' => [static function (): void {
            $user = ZitadelFakeIssuer::create()->user('robot')
                ->asService()
                ->withRole(new ZitadelRole('admin'))
                ->withScope(new ZitadelScope('orders:read'));
            $request = $user->request(new Psr17Factory(), 'GET', 'https://api.test/');
            $principal = $request->getAttribute(ZitadelPrincipal::class);
            self::assertInstanceOf(ZitadelPrincipal::class, $principal);
            self::assertTrue($principal->hasRole(new ZitadelRole('admin'), new ZitadelTeamId('team-1')));
        }];
    }

    #[DataProvider('clockAndRandomCases')]
    public function testClockAndRandom(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function clockAndRandomCases(): iterable
    {
        yield 'advance by an interval' => [static function (): void {
            $clock = new ZitadelFixedClock(10);
            $clock->advance(new \DateInterval('PT1S'));
            self::assertSame(11, $clock->now()->getTimestamp());
        }];
        yield 'random bytes repeat' => [static function (): void {
            self::assertSame('aba', new \Random\Randomizer(new ZitadelFixedRandom('ab'))->getBytes(3));
        }];
        yield 'the same seed gives the same' => [static function (): void {
            self::assertSame(new ZitadelFixedRandom('a')->generate(), new ZitadelFixedRandom('a')->generate());
        }];
    }

    public function testAServiceTokenNamesItsAudienceAndClient(): void
    {
        $user = ZitadelFakeIssuer::create()->user('ada')->asService()->withScope(new ZitadelScope('s'));

        $claims = ZitadelJwt::parse($user->token('a')->reveal())->claims;

        self::assertSame('a', $claims->string('aud'));
        self::assertSame('ada', $claims->string('client_id'));
        self::assertSame('s', $claims->string('scope'));
    }

    #[DataProvider('fakeUserRequestCases')]
    public function testFakeUserRequest(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function fakeUserRequestCases(): iterable
    {
        yield 'the address' => [static function (): void {
            $request = ZitadelFakeIssuer::create()->user('ada')->withMfa()->request(new Psr17Factory(), 'GET', 'https://api.test/x');
            self::assertSame('/x', $request->getUri()->getPath());
        }];
        yield 'a token of the user' => [static function (): void {
            $request = ZitadelFakeIssuer::create()->user('ada')->withMfa()->request(new Psr17Factory(), 'GET', 'https://api.test/x');
            $claims = ZitadelJwt::parse(substr($request->getHeaderLine('Authorization'), 7))->claims;
            self::assertSame('ada', $claims->string('sub'));
        }];
        yield 'the session of the user' => [static function (): void {
            $request = ZitadelFakeIssuer::create()->user('ada')->withMfa()->request(new Psr17Factory(), 'GET', 'https://api.test/x');
            $session = $request->getAttribute(ZitadelUserSession::class);
            self::assertInstanceOf(ZitadelUserSession::class, $session);
            self::assertSame('ada', $session->userId->value);
            self::assertSame('mfa', $session->acr);
        }];
    }
}
