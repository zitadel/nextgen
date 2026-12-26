<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Session;

use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Identifier\ZitadelProjectId;
use Zitadel\Auth\Session\ZitadelCookie;
use Zitadel\Auth\Session\ZitadelHostedSession;
use Zitadel\Auth\Tests\AuthTestCase;

final class ZitadelHostedSessionTest extends AuthTestCase
{
    public function testAcceptsASessionOfItsOwnProjectOnly(): void
    {
        $source = $this->source()->forServer($this->issuer->issuer);
        $this->issuer->answer('/api/v1/sessions/me', ['session_id' => 's', 'project_id' => 'p', 'user_id' => 'u']);
        $request = $this->request(cookies: [new ZitadelCookie($source->cookieName, 'tok', 60)]);

        self::assertSame('u', $source->load($request)?->userId->value);
        self::assertSame('__Host-zitadel_session=tok', array_last($this->issuer->requests)?->getHeaderLine('Cookie'));
        $this->issuer->answer('/api/v1/sessions/me', ['session_id' => 's', 'project_id' => 'other', 'user_id' => 'u']);
        self::assertNull($source->load($request));
        self::assertNull($source->load($this->request()));
    }

    public function testEndsTheSessionWithTheCsrfToken(): void
    {
        $source = $this->source()->forServer($this->issuer->issuer);
        $this->issuer->answer('/api/v1/sessions/me', ['session_id' => 's', 'project_id' => 'p', 'user_id' => 'u']);
        $this->issuer->answer('/api/v1/sessions/me/csrf', ['csrf_token' => 'x']);
        $session = $source->load($this->request(cookies: [new ZitadelCookie($source->cookieName, 'tok', 60)]));
        self::assertNotNull($session);
        $this->issuer->answer('/api/v1/sessions/me', []);

        $cookies = $source->end($session);

        self::assertSame(0, $cookies[0]->maxAge ?? null);
        self::assertSame('x', array_last($this->issuer->requests)?->getHeaderLine('X-Zitadel-CSRF'));
    }

    public function testNeedsAServerAddress(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        $source = $this->source();
        $source->load($this->request(cookies: [new ZitadelCookie($source->cookieName, 'tok', 60)]));
    }

    private function source(): ZitadelHostedSession
    {
        return new ZitadelHostedSession(new ZitadelProjectId('p'), new ZitadelSecret('s'), $this->http(), $this->clock);
    }

    public function testDropsTheHostPrefixOnLoopbackHttp(): void
    {
        self::assertSame('zitadel_session_p', $this->source()->forServer($this->issuer->issuer, false)->cookieName);
    }
}
