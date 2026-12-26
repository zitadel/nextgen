<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Logout;

use Zitadel\Auth\Failure\ZitadelCallbackInvalidException;
use Zitadel\Auth\Logout\ZitadelLogoutStartOptions;
use Zitadel\Auth\Tests\AuthTestCase;

final class ZitadelLogoutTest extends AuthTestCase
{
    public function testEndsTheSessionHereAndAtZitadel(): void
    {
        $auth = $this->auth();
        $cookies = $this->logIn($auth)->cookies;
        $redirect = $auth->logout->start($this->request($cookies), new ZitadelLogoutStartOptions('/bye', revokeTokens: true));
        parse_str((string) $redirect->location->getRawQuery(), $query);

        self::assertSame('/logout', $redirect->location->getPath());
        self::assertArrayHasKey('id_token_hint', $query);
        self::assertSame('https://app.example.com/auth/logout/callback', $query['post_logout_redirect_uri'] ?? null);
        self::assertSame(['token' => 'access-1'], $this->issuer->lastForm());
        self::assertSame(0, $redirect->cookies[0]->maxAge);

        self::assertIsString($query['state'] ?? null);
        $done = $auth->logout->finish($this->request($redirect->cookies, ['state' => $query['state']]));
        self::assertSame('/bye', $done->location->toString());
    }

    public function testOnlyRedirectsWithoutASession(): void
    {
        self::assertSame('/', $this->auth()->logout->start($this->request())->location->toString());
    }

    public function testRefusesAForeignAnswer(): void
    {
        $this->expectException(ZitadelCallbackInvalidException::class);

        $this->auth()->logout->finish($this->request(query: ['state' => 'x']));
    }
}
