<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Tests\Security;

use PHPUnit\Framework\TestCase;
use Symfony\Component\HttpFoundation\Request;
use Symfony\Component\Security\Core\Exception\AuthenticationException;
use Zitadel\Auth\Symfony\Security\ZitadelBearerAuthenticator;
use Zitadel\Auth\Symfony\Tests\Fixtures;
use Zitadel\Auth\Symfony\Tests\Kernel;

final class ZitadelBearerAuthenticatorTest extends TestCase
{
    public function testSupportsARequestWithAToken(): void
    {
        $authenticator = $this->authenticator();

        self::assertTrue($authenticator->supports(Request::create('/api/a', server: ['HTTP_AUTHORIZATION' => 'Bearer t'])));
        self::assertTrue($authenticator->supports(Request::create('/api/a?access_token=t')));
        self::assertFalse($authenticator->supports(Request::create('/api/a')));
    }

    public function testAnswersWithTheRefusalOfTheLibrary(): void
    {
        $authenticator = $this->authenticator();
        $request = Request::create('/api/a', server: ['HTTP_AUTHORIZATION' => 'Bearer not.a.token']);
        try {
            $authenticator->authenticate($request);
            self::fail('The token passed.');
        } catch (AuthenticationException $e) {
            $response = $authenticator->onAuthenticationFailure($request, $e);
        }

        self::assertSame(401, $response->getStatusCode());
        self::assertStringContainsString('invalid_token', (string) $response->headers->get('WWW-Authenticate'));
    }

    public function testAsksForATokenAsTheEntryPoint(): void
    {
        $response = $this->authenticator()->start(Request::create('/api/a'));

        self::assertSame(401, $response->getStatusCode());
        self::assertStringContainsString('resource_metadata=', (string) $response->headers->get('WWW-Authenticate'));
    }

    private function authenticator(): ZitadelBearerAuthenticator
    {
        $kernel = Fixtures::kernel(new Kernel(['resources' => ['orders' => ['url' => 'https://orders.example.com']]]));
        $authenticator = Fixtures::service($kernel, 'zitadel.authenticator.orders');
        self::assertInstanceOf(ZitadelBearerAuthenticator::class, $authenticator);

        return $authenticator;
    }
}
