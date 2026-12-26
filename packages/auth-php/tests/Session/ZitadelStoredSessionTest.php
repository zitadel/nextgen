<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Session;

use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Failure\ZitadelLoginRequiredException;
use Zitadel\Auth\Session\ZitadelMemoryStore;
use Zitadel\Auth\Session\ZitadelStoredSession;
use Zitadel\Auth\Tests\AuthTestCase;
use Zitadel\Auth\ZitadelAuthOptions;

final class ZitadelStoredSessionTest extends AuthTestCase
{
    public function testKeepsOnlyTheSealedIdInTheCookieAndNeverRevivesADeletedSession(): void
    {
        $config = $this->config();
        self::assertNotNull($config->lifetime);
        $store = new ZitadelMemoryStore();
        $source = new ZitadelStoredSession($store, new ZitadelSealer($config->secrets), $config->lifetime, $this->clock);
        $auth = $this->auth(new ZitadelAuthOptions(sessionSource: $source, clock: $this->clock));
        $cookies = $this->logIn($auth)->cookies;
        $session = $auth->sessions->load($this->request($cookies));
        self::assertNotNull($session);
        self::assertLessThan(200, strlen($cookies[0]->value));

        $store->delete($session->id);
        self::assertNull($auth->sessions->load($this->request($cookies)));
        $this->expectException(ZitadelLoginRequiredException::class);
        self::assertSame([], $source->save($session));
    }
}
