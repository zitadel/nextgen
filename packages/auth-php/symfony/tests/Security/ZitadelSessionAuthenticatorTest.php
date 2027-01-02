<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Tests\Security;

use Nyholm\Psr7\Factory\Psr17Factory;
use PHPUnit\Framework\TestCase;
use Symfony\Bundle\SecurityBundle\Security;
use Symfony\Component\HttpFoundation\Request;
use Symfony\Component\Security\Core\Exception\AuthenticationException;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Grant\ZitadelTokenSet;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Port\ZitadelFileLocker;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Session\ZitadelCookie;
use Zitadel\Auth\Session\ZitadelSessions;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Session\ZitadelUserSessionSourceInterface;
use Zitadel\Auth\Symfony\Security\ZitadelSessionAuthenticator;
use Zitadel\Auth\Symfony\Security\ZitadelToken;
use Zitadel\Auth\Symfony\Security\ZitadelUserFactory;
use Zitadel\Auth\Symfony\Tests\Fixtures;
use Zitadel\Auth\Symfony\Tests\Kernel;
use Zitadel\Auth\Symfony\ZitadelAuthFactory;
use Zitadel\Auth\Symfony\ZitadelRequestAdapter;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\ZitadelAuthOptions;

final class ZitadelSessionAuthenticatorTest extends TestCase
{
    public function testSupportsTheCallbackAndALoadedSession(): void
    {
        $authenticator = $this->authenticator();
        $loaded = Request::create('http://localhost/', server: []);
        $loaded->attributes->set(ZitadelPrincipal::class, Fixtures::principal());

        self::assertTrue($authenticator->supports(Request::create('http://localhost/auth/callback')));
        self::assertTrue($authenticator->supports($loaded));
        self::assertFalse($authenticator->supports(Request::create('http://localhost/')));
        // A session does not authenticate a write from another origin.
        $loaded->headers->set('Sec-Fetch-Site', 'cross-site');
        self::assertTrue($authenticator->supports($loaded));
        $loaded->setMethod('POST');
        self::assertFalse($authenticator->supports($loaded));
    }

    public function testMakesATokenWithThePrincipal(): void
    {
        $authenticator = $this->authenticator();
        $request = Request::create('http://localhost/');
        $request->attributes->set(ZitadelPrincipal::class, $principal = Fixtures::principal());

        $token = $authenticator->createToken($authenticator->authenticate($request), 'main');

        self::assertSame($principal, ZitadelToken::principal($token));
        self::assertFalse($token->hasAttribute(ZitadelToken::LOGIN));
        self::assertNull($authenticator->onAuthenticationSuccess($request, $token, 'main'));
    }

    public function testRefusesACallbackWithoutALogin(): void
    {
        $this->expectException(AuthenticationException::class);

        $this->authenticator()->authenticate(Request::create('http://localhost/auth/callback?code=c&state=s'));
    }

    public function testSendsABrowserToTheLoginAndOthersAway(): void
    {
        $authenticator = $this->authenticator();

        $browser = $authenticator->start(Request::create('http://localhost/a', server: ['HTTP_ACCEPT' => 'text/html']));
        $client = $authenticator->start(Request::create('http://localhost/a', 'POST', server: ['HTTP_ACCEPT' => 'application/json']));

        self::assertSame('/auth/login?return_to=%2Fa', $browser->headers->get('Location'));
        self::assertSame(401, $client->getStatusCode());

        // A session does not authenticate a write from another origin.
        $foreign = Request::create('http://localhost/a', 'POST', server: ['HTTP_SEC_FETCH_SITE' => 'cross-site']);
        $foreign->attributes->set(ZitadelUserSession::class, new ZitadelUserSession(
            id: new ZitadelSessionId('s'),
            userId: Fixtures::principal()->id,
            tokens: new ZitadelTokenSet(Fixtures::issuer()->user('ada')->token('app'), null),
            createdAt: time(),
            lastUsed: time(),
            clock: new ZitadelFixedClock(time()),
        ));
        self::assertSame(403, $authenticator->start($foreign)->getStatusCode());
    }

    private function authenticator(): ZitadelSessionAuthenticator
    {
        $authenticator = Fixtures::service(Fixtures::kernel(new Kernel()), 'zitadel.authenticator.session');
        self::assertInstanceOf(ZitadelSessionAuthenticator::class, $authenticator);

        return $authenticator;
    }

    public function testAnswers503ForAGuestWhenZitadelDoesNotAnswer(): void
    {
        $server = Fixtures::sessionServer(500);
        $auth = Fixtures::hosted($server);
        $request = Request::create('http://localhost/a', server: ['HTTP_ACCEPT' => 'text/html'], cookies: ['zitadel_session_abc' => 'tok']);
        $request->attributes->set(ZitadelSessions::CHECKED, [$auth->sessions, new ZitadelServerUnavailableException('down')]);
        $authenticator = new ZitadelSessionAuthenticator($auth, new ZitadelRequestAdapter(new Psr17Factory()), new ZitadelUserFactory(), self::createStub(Security::class));

        self::assertSame(503, $authenticator->start($request)->getStatusCode());
        self::assertSame([], $server->requests);
    }

    public function testTheCookiesOfTheGuardAreSecureExceptOnTheOwnMachine(): void
    {
        $issuer = Fixtures::issuer();
        $now = time();
        $session = new ZitadelUserSession(
            id: new ZitadelSessionId('s'),
            userId: $issuer->user('ada')->id,
            tokens: new ZitadelTokenSet($issuer->user('ada')->token('app'), $now + 3600),
            createdAt: $now - 600,
            lastUsed: $now - 600,
            clock: new ZitadelFixedClock($now),
        );
        $source = self::createStub(ZitadelUserSessionSourceInterface::class);
        $source->method('load')->willReturn($session);
        $source->method('save')->willReturn([new ZitadelCookie('a', '1', 60, secure: false)]);
        $auth = ZitadelAuthFactory::create(
            Fixtures::SETTINGS,
            '/auth/callback',
            $issuer,
            new Psr17Factory(),
            new ZitadelMemoryCache(),
            new ZitadelFileLocker(),
            options: new ZitadelAuthOptions(sessionSource: $source),
        );
        $authenticator = new ZitadelSessionAuthenticator($auth, new ZitadelRequestAdapter(new Psr17Factory()), new ZitadelUserFactory(), self::createStub(Security::class));

        foreach (['http://app.example.com/a' => true, 'http://localhost/a' => false] as $url => $secure) {
            $cookies = $authenticator->start(Request::create($url))->headers->getCookies();

            self::assertCount(1, $cookies, $url);
            self::assertSame($secure, $cookies[0]->isSecure(), $url);
        }
    }
}
