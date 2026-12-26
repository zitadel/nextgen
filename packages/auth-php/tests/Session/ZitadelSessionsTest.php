<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Session;

use Zitadel\Auth\Failure\ZitadelLoginRequiredException;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Tests\AuthTestCase;

final class ZitadelSessionsTest extends AuthTestCase
{
    public function testRenewsAnExpiringTokenBeforeTheHandler(): void
    {
        $auth = $this->auth();
        $cookies = $this->logIn($auth)->cookies;
        $this->clock->advance(290);
        $this->issuer->answer('/token', ['access_token' => 'access-2', 'refresh_token' => 'refresh-2', 'token_type' => 'Bearer', 'expires_in' => 300]);
        [$session, $new] = $auth->sessions->fresh($this->request($cookies));

        self::assertSame('access-2', $session?->accessToken()->reveal());
        self::assertNotSame([], $new);
    }

    public function testKeepsTheCookieSessionWhenARenewalIsRefused(): void
    {
        $auth = $this->auth();
        $cookies = $this->logIn($auth)->cookies;
        $this->clock->advance(290);
        $this->issuer->answer('/token', ['error' => 'invalid_grant'], 400);
        [$session, $new] = $auth->sessions->fresh($this->request($cookies));

        self::assertNotNull($session);
        self::assertSame([], $new);
        $this->clock->advance(120);
        self::assertSame([null, []], $auth->sessions->fresh($this->request($cookies)));
    }

    public function testKeepsTheSessionWhenTheServerIsDown(): void
    {
        $auth = $this->auth();
        $cookies = $this->logIn($auth)->cookies;
        $this->clock->advance(290);
        $this->issuer->answer('/token', [], 503);

        self::assertNotNull($auth->sessions->fresh($this->request($cookies))[0]);
    }

    public function testAnotherTeamNeedsANewLogin(): void
    {
        $auth = $this->auth();
        $session = $this->logIn($auth)->session;
        $this->expectException(ZitadelLoginRequiredException::class);

        $auth->sessions->switchTeam($session, new ZitadelTeamId('other'));
    }

    public function testNamesTheLoginOfAnotherTeam(): void
    {
        $auth = $this->auth();
        $session = $auth->sessions->fresh($this->request($this->logIn($auth)->cookies))[0];
        self::assertNotNull($session);

        try {
            $auth->sessions->switchTeam($session, new \Zitadel\Auth\Identifier\ZitadelTeamId('b'));
            self::fail('No login was asked for.');
        } catch (\Zitadel\Auth\Failure\ZitadelLoginRequiredException $e) {
            self::assertSame('/auth/login?team=b', $e->loginUrl?->toString());
        }
    }
}
