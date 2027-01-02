<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Session;

use PHPUnit\Framework\Attributes\DataProvider;
use Psr\Http\Message\RequestInterface;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Credential\ZitadelRefreshToken;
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
use Zitadel\Auth\Session\ZitadelCookie;
use Zitadel\Auth\Session\ZitadelMemoryStore;
use Zitadel\Auth\Session\ZitadelSessions;
use Zitadel\Auth\Session\ZitadelStoredSession;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Session\ZitadelUserSessionSourceInterface;

final class SessionTest extends SessionTestCase
{
    public function testRenewsAnExpiringTokenAndReturnsTheNewCookie(): void
    {
        $source = $this->cookieSource();
        $cookies = $source->save($this->session(['orders:read']));
        $this->clock->advance(600);
        $this->issuer->answer('/token', ['access_token' => 'access-new', 'refresh_token' => 'refresh-new', 'token_type' => 'Bearer', 'expires_in' => 600]);
        [$session, $set] = $this->sessions($source)->fresh($this->request($cookies));
        self::assertNotNull($session);
        self::assertNotSame([], $set);
        self::assertSame('access-new', $session->accessToken()->reveal());
    }

    public function testKeepsTheSessionWhenTheServerIsDown(): void
    {
        $source = $this->cookieSource();
        $cookies = $source->save($this->session());
        $this->clock->advance(590);
        $this->issuer->answer('/token', [], 503);
        [$session] = $this->sessions($source)->fresh($this->request($cookies));
        self::assertNotNull($session);
        $this->clock->advance(20);
        $this->expectException(ZitadelServerUnavailableException::class);
        $session->accessToken();
    }

    public function testEndsALoginWithoutARefreshTokenWithItsToken(): void
    {
        $source = $this->cookieSource();
        $sessions = $this->sessions($source);
        $last = $this->session();
        $cookies = $source->save($last->withTokens(new ZitadelTokenSet(
            $last->tokens->accessToken,
            $this->clock->now()->getTimestamp() + 10,
            null,
            null,
            $last->tokens->scopes,
        )));
        $this->clock->advance(10);
        self::assertSame([null, []], $sessions->fresh($this->request($cookies)));
    }

    public function testDescribesTheCaller(): void
    {
        $principal = $this->session()->principal(new ZitadelV4Dialect());
        self::assertSame(ZitadelPrincipalKind::User, $principal->kind);
        self::assertSame('ada', $principal->id->value);
    }

    public function testSwitchesOnlyToTheActiveTeamWithoutANewLogin(): void
    {
        $sessions = $this->sessions($this->cookieSource());
        $session = $this->session()->withTeam(new ZitadelTeamId('a'));
        self::assertSame($session, $sessions->switchTeam($session, new ZitadelTeamId('a')));
    }

    public function testNeedsALoginForAResourceThatItHasNoTokenFor(): void
    {
        $this->expectException(ZitadelLoginRequiredException::class);
        $this->session()->accessTokenFor(new ZitadelResourceUrl('https://api.test'));
    }

    #[DataProvider('freshRenewsCases')]
    public function testFreshRenews(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function freshRenewsCases(): iterable
    {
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
        yield 'the session ends later' => [static function (self $t): void {
            $source = $t->cookieSource();
            $sessions = $t->sessions($source);
            $cookies = $source->save($t->session());
            $t->issuer->answer('/token', ['error' => 'invalid_request'], 400);
            $t->clock->advance(720);
            self::assertSame([null, []], $sessions->fresh($t->request($cookies)));
        }];
    }

    public function testEndsAStoredSessionAfterARefusal(): void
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

    public function testRenewsAStoredSessionOnceForParallelRequestsAndSavesIt(): void
    {
        $source = new ZitadelStoredSession(new ZitadelMemoryStore(), $this->sealer(), $this->lifetime(), $this->clock);
        $cookies = $source->save($this->session());
        $sessions = $this->sessions($source);
        $this->clock->advance(600);
        $this->issuer->answer('/token', ['access_token' => 'access-new', 'refresh_token' => 'refresh-1', 'token_type' => 'Bearer', 'expires_in' => 600]);

        $sessions->fresh($this->request($cookies));
        $sessions->fresh($this->request($cookies));

        self::assertCount(1, array_filter($this->issuer->requests, static fn(RequestInterface $r): bool => $r->getUri()->getPath() === '/token'));
        self::assertSame('refresh-1', $sessions->load($this->request($cookies))?->tokens->refreshToken?->reveal());
    }

    public function testATemporaryRenewalFailureWritesNoTokensBackToTheStore(): void
    {
        $store = new ZitadelMemoryStore();
        $source = new ZitadelStoredSession($store, $this->sealer(), $this->lifetime(), $this->clock);
        $now = $this->clock->now()->getTimestamp();
        $login = $this->session()->withTokens(new ZitadelTokenSet(
            new ZitadelAccessToken('access-old'),
            $now + 10,
            new ZitadelRefreshToken('refresh-old'),
        ));
        $cookies = $source->save($login);
        $stored = $store->read($login->id);
        $this->clock->advance(600);
        $this->issuer->answer('/token', [], 503);

        $this->sessions($source)->fresh($this->request($cookies));

        self::assertSame($stored, $store->read($login->id));
    }

    public function testNeverDeletesTheCookieAfterARefusal20sLaterGivesTryAgain(): void
    {
        $source = $this->cookieSource();
        $sessions = $this->sessions($source);
        $now = $this->clock->now()->getTimestamp();
        $cookies = $source->save($this->session()->withTokens(new ZitadelTokenSet(
            new ZitadelAccessToken('access-old'),
            $now + 10,
            new ZitadelRefreshToken('refresh-old'),
        )));
        $this->issuer->answer('/token', ['error' => 'invalid_request'], 400);
        $this->clock->advance(20);

        [$session, $set] = $sessions->fresh($this->request($cookies));

        self::assertSame([], $set);
        $this->expectException(ZitadelTryAgainException::class);
        $session?->accessToken();
    }

    #[DataProvider('switchTeamCases')]
    public function testSwitchTeam(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function switchTeamCases(): iterable
    {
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

    public function testGivesTheTokenUntilItExpiresThenTryAgain(): void
    {
        $session = $this->session();
        $this->clock->advance(599);
        self::assertSame('access-old', $session->accessToken()->reveal());
        $this->clock->advance(1);
        $this->expectException(ZitadelTryAgainException::class);
        $session->accessToken();
    }

    #[DataProvider('principalAndContextCases')]
    public function testPrincipalAndContext(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function principalAndContextCases(): iterable
    {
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
    }

    public function testDoesNotRenewOnLoadSoThatNoCookieIsLost(): void
    {
        $source = $this->cookieSource();
        $sessions = $this->sessions($source);
        $cookies = $source->save($this->session());
        $this->clock->advance(590);

        $sessions->load($this->request($cookies));

        self::assertSame([], $this->issuer->requests);
    }

    public function testGivesThePrincipalTheGrantedScopes(): void
    {
        $principal = $this->session(['orders:read'])->principal(new ZitadelV4Dialect());

        self::assertTrue($principal->hasScope(new ZitadelScope('orders:read')));
        self::assertFalse($principal->hasScope(new ZitadelScope('orders:write')));
    }

    public function testClearsTheCookieOfAnExpiredSession(): void
    {
        $cookies = $this->cookieSource()->save($this->session());
        $this->clock->advance(3600);

        [$session, $set] = $this->sessions($this->cookieSource())->fresh($this->request($cookies));

        self::assertNull($session);
        self::assertCount(10, $set);
        self::assertSame([0], array_values(array_unique(array_map(static fn(ZitadelCookie $c): ?int => $c->maxAge, $set))));
        self::assertContains('__Host-zitadel-session', array_map(static fn(ZitadelCookie $c): string => $c->name, $set));
    }

    public function testClearsTheStoredCookieOfAnExpiredSession(): void
    {
        $store = new ZitadelMemoryStore();
        $source = new ZitadelStoredSession($store, $this->sealer(), $this->lifetime(), $this->clock);
        $login = $this->session();
        $cookies = $source->save($login);
        $this->clock->advance(3600);

        [$session, $set] = $this->sessions($source)->fresh($this->request($cookies));

        self::assertNull($session);
        self::assertCount(1, $set);
        self::assertSame(0, $set[0]->maxAge);
        self::assertNull($store->read($login->id));
    }

    public function testKeepsACookieThatTheLibraryDidNotSeal(): void
    {
        $forged = new ZitadelCookie('__Host-zitadel-session', 'forged', 60);

        self::assertSame([null, []], $this->sessions($this->cookieSource())->fresh($this->request([$forged])));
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
