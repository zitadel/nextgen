<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Session;

use PHPUnit\Framework\Attributes\DataProvider;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Dialect\ZitadelV4Dialect;
use Zitadel\Auth\Failure\ZitadelLoginRequiredException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Failure\ZitadelTryAgainException;
use Zitadel\Auth\Grant\ZitadelTokenRenewer;
use Zitadel\Auth\Grant\ZitadelTokenSet;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Session\ZitadelMemoryStore;
use Zitadel\Auth\Session\ZitadelSessions;
use Zitadel\Auth\Session\ZitadelStoredSession;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Session\ZitadelUserSessionSourceInterface;

final class SessionTest extends SessionTestCase
{
    #[DataProvider('freshRenewsCases')]
    public function testFreshRenews(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function freshRenewsCases(): iterable
    {
        yield 'a new token and cookie' => [static function (self $t): void {
            $source = $t->cookieSource();
            $cookies = $source->save($t->session(['orders:read']));
            $t->clock->advance(600);
            $t->issuer->answer('/token', ['access_token' => 'access-new', 'refresh_token' => 'refresh-new', 'token_type' => 'Bearer', 'expires_in' => 600]);
            [$session, $set] = $t->sessions($source)->fresh($t->request($cookies));
            self::assertNotNull($session);
            self::assertNotSame([], $set);
            self::assertSame('access-new', $session->accessToken()->reveal());
        }];
        yield 'an answer without scope keeps the scopes' => [static function (self $t): void {
            $source = $t->cookieSource();
            $cookies = $source->save($t->session(['orders:read']));
            $t->clock->advance(600);
            $t->issuer->answer('/token', ['access_token' => 'access-new', 'refresh_token' => 'refresh-new', 'token_type' => 'Bearer', 'expires_in' => 600]);
            [$session, $set] = $t->sessions($source)->fresh($t->request($cookies));
            self::assertNotNull($session);
            self::assertSame(['orders:read'], array_map(static fn(ZitadelScope $s): string => $s->value, $session->tokens->scopes));
        }];
    }

    #[DataProvider('refusedRenewalKeepsTheCookieCases')]
    public function testRefusedRenewalKeepsTheCookie(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function refusedRenewalKeepsTheCookieCases(): iterable
    {
        yield 'the token that still works' => [static function (self $t): void {
            $source = $t->cookieSource();
            $sessions = $t->sessions($source);
            $cookies = $source->save($t->session());
            $t->issuer->answer('/token', ['error' => 'invalid_request'], 400);
            $t->clock->advance(599);
            [$session, $set] = $sessions->fresh($t->request($cookies));
            self::assertSame('access-old', $session?->accessToken()->reveal());
            self::assertSame([], $set);
        }];
        yield 'an expired token is not given' => [static function (self $t): void {
            $source = $t->cookieSource();
            $sessions = $t->sessions($source);
            $cookies = $source->save($t->session());
            $t->issuer->answer('/token', ['error' => 'invalid_request'], 400);
            $t->clock->advance(601);
            [$session, $set] = $sessions->fresh($t->request($cookies));
            self::assertNotNull($session);
            self::assertSame([], $set);
            $t->expectException(ZitadelTryAgainException::class);
            $session->accessToken();
        }];
        yield 'without a refresh token the login ends with its token' => [static function (self $t): void {
            $source = $t->cookieSource();
            $sessions = $t->sessions($source);
            $last = $t->session();
            $cookies = $source->save($last->withTokens(new ZitadelTokenSet(
                $last->tokens->accessToken,
                $t->clock->now()->getTimestamp() + 10,
                null,
                null,
                $last->tokens->scopes,
            )));
            $t->clock->advance(10);
            self::assertSame([null, []], $sessions->fresh($t->request($cookies)));
        }];
        yield 'the session ends later' => [static function (self $t): void {
            $source = $t->cookieSource();
            $sessions = $t->sessions($source);
            $cookies = $source->save($t->session());
            $t->issuer->answer('/token', ['error' => 'invalid_request'], 400);
            $t->clock->advance(720);
            self::assertSame([null, []], $sessions->fresh($t->request($cookies)));
        }];
        yield 'a server that is down keeps the session' => [static function (self $t): void {
            $source = $t->cookieSource();
            $cookies = $source->save($t->session());
            $t->clock->advance(590);
            $t->issuer->answer('/token', [], 503);
            [$session] = $t->sessions($source)->fresh($t->request($cookies));
            self::assertNotNull($session);
            $t->clock->advance(20);
            $t->expectException(ZitadelServerUnavailableException::class);
            $session->accessToken();
        }];
    }

    public function testRefusedRenewalEndsAStoredSession(): void
    {
        $store = new ZitadelMemoryStore();
        $source = new ZitadelStoredSession($store, $this->sealer(), $this->lifetime(), $this->clock);
        $login = $this->session();
        $cookies = $source->save($login);
        $this->clock->advance(600);
        $this->issuer->answer('/token', ['error' => 'invalid_grant'], 400);

        [$session, $set] = $this->sessions($source)->fresh($this->request($cookies));

        self::assertNull($session);
        self::assertCount(1, $set);
        self::assertSame(0, $set[0]->maxAge);
        self::assertNull($store->read($login->id));
    }

    #[DataProvider('switchTeamCases')]
    public function testSwitchTeam(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function switchTeamCases(): iterable
    {
        yield 'the same team' => [static function (self $t): void {
            $sessions = $t->sessions($t->cookieSource());
            $session = $t->session()->withTeam(new ZitadelTeamId('a'));
            self::assertSame($session, $sessions->switchTeam($session, new ZitadelTeamId('a')));
        }];
        yield 'another team needs a login' => [static function (self $t): void {
            $sessions = $t->sessions($t->cookieSource());
            $session = $t->session()->withTeam(new ZitadelTeamId('a'));
            try {
                $sessions->switchTeam($session, new ZitadelTeamId('b'));
                self::fail('No login was asked for.');
            } catch (ZitadelLoginRequiredException $e) {
                self::assertSame('/auth/login?team=b', $e->loginUrl?->toString());
            }
        }];
    }

    #[DataProvider('principalAndContextCases')]
    public function testPrincipalAndContext(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function principalAndContextCases(): iterable
    {
        yield 'the principal is the user' => [static function (self $t): void {
            $principal = $t->session()->principal(new ZitadelV4Dialect());
            self::assertSame(ZitadelPrincipalKind::User, $principal->kind);
            self::assertSame('ada', $principal->id->value);
        }];
        yield 'the principal holds the actor and the amr of the login' => [static function (self $t): void {
            $principal = $t->session(amr: ['mfa'], actor: new ZitadelUserId('boss'))->principal(new ZitadelV4Dialect());
            self::assertSame(['mfa'], $principal->amr);
            self::assertSame('boss', $principal->actor?->value);
        }];
        yield 'the request of a caller holds the session' => [static function (self $t): void {
            $request = $t->issuer->user('ada')->request($t->factory, 'GET', 'https://app.example.com/');
            $held = $request->getAttribute(ZitadelUserSession::class);
            self::assertInstanceOf(ZitadelUserSession::class, $held);
            self::assertSame('session-ada', $held->id->value);
        }];
        yield 'no other request does' => [static function (self $t): void {
            self::assertNull($t->request()->getAttribute(ZitadelUserSession::class));
        }];
        yield 'the token until it expires' => [static function (self $t): void {
            $session = $t->session();
            $t->clock->advance(599);
            self::assertSame('access-old', $session->accessToken()->reveal());
        }];
        yield 'no token for another API' => [static function (self $t): void {
            $t->expectException(ZitadelLoginRequiredException::class);
            $t->session()->accessTokenFor(new ZitadelResourceUrl('https://api.test'));
        }];
        yield 'no token after it expired' => [static function (self $t): void {
            $session = $t->session();
            $t->clock->advance(600);
            $t->expectException(ZitadelTryAgainException::class);
            $session->accessToken();
        }];
    }

    public function testLoadDoesNotRenewTheToken(): void
    {
        $source = $this->cookieSource();
        $sessions = $this->sessions($source);
        $cookies = $source->save($this->session());
        $this->clock->advance(590);

        $sessions->load($this->request($cookies));

        self::assertSame([], $this->issuer->requests);
    }

    public function testTheGrantedScopesOfASessionAreThoseOfItsPrincipal(): void
    {
        $principal = $this->session(['orders:read'])->principal(new ZitadelV4Dialect());

        self::assertTrue($principal->hasScope(new ZitadelScope('orders:read')));
        self::assertFalse($principal->hasScope(new ZitadelScope('orders:write')));
    }

    private function sessions(ZitadelUserSessionSourceInterface $source): ZitadelSessions
    {
        $auth = $this->auth();

        return new ZitadelSessions(
            $source,
            new ZitadelTokenRenewer($auth->tokenClient, $this->sealer(), $auth->services),
            $this->clock,
            '/auth/login',
        );
    }
}
