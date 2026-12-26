<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Guard;

use Zitadel\Auth\Guard\ZitadelProceed;
use Zitadel\Auth\Guard\ZitadelRefuse;
use Zitadel\Auth\Login\ZitadelRedirect;
use Zitadel\Auth\Tests\AuthTestCase;

final class ZitadelLoginGuardTest extends AuthTestCase
{
    public function testRedirectsABrowserAndRefusesOtherRequests(): void
    {
        $guard = $this->auth()->guards->login();
        $browser = $guard->decide($this->request(path: '/orders?a=1')->withHeader('Accept', 'text/html'));
        $api = $guard->decide($this->request(path: '/orders'));

        self::assertInstanceOf(ZitadelRedirect::class, $browser);
        self::assertSame('/auth/login?return_to=%2Forders%3Fa%3D1', $browser->location->toString());
        self::assertInstanceOf(ZitadelRefuse::class, $api);
        self::assertSame(401, $api->status);
    }

    public function testPassesASession(): void
    {
        $auth = $this->auth();
        $result = $auth->guards->login()->decide($this->request($this->logIn($auth)->cookies));

        self::assertInstanceOf(ZitadelProceed::class, $result);
        self::assertSame('user-1', $result->principal?->id->value);
    }
}
