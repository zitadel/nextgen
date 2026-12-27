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
use Zitadel\Auth\Session\ZitadelSessions;
use Zitadel\Auth\Symfony\Security\ZitadelSessionAuthenticator;
use Zitadel\Auth\Symfony\Security\ZitadelToken;
use Zitadel\Auth\Symfony\Security\ZitadelUserFactory;
use Zitadel\Auth\Symfony\Tests\Fixtures;
use Zitadel\Auth\Symfony\Tests\Kernel;
use Zitadel\Auth\Symfony\ZitadelRequestAdapter;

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
        $request->attributes->set(ZitadelSessions::CHECKED, new ZitadelServerUnavailableException('down'));
        $authenticator = new ZitadelSessionAuthenticator($auth, new ZitadelRequestAdapter(new Psr17Factory()), new ZitadelUserFactory(), self::createStub(Security::class));

        self::assertSame(503, $authenticator->start($request)->getStatusCode());
        self::assertSame([], $server->requests);
    }
}
