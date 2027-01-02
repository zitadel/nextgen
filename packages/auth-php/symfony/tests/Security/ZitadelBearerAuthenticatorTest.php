<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Tests\Security;

use Nyholm\Psr7\Factory\Psr17Factory;
use Nyholm\Psr7\Request as PsrRequest;
use PHPUnit\Framework\TestCase;
use Symfony\Bundle\SecurityBundle\Security;
use Symfony\Component\HttpFoundation\Request;
use Symfony\Component\Security\Core\Exception\AuthenticationException;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Proof\ZitadelDPoPSender;
use Zitadel\Auth\Symfony\Security\ZitadelBearerAuthenticator;
use Zitadel\Auth\Symfony\Security\ZitadelUserFactoryInterface;
use Zitadel\Auth\Symfony\Tests\DpopKeys;
use Zitadel\Auth\Symfony\Tests\Fixtures;
use Zitadel\Auth\Symfony\Tests\Kernel;
use Zitadel\Auth\Symfony\ZitadelRequestAdapter;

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

    public function testAProvenRequestKeepsTheNonceForTheResponseAndItsBody(): void
    {
        $url = 'https://orders.example.com/api';
        $issuer = Fixtures::issuer();
        $auth = Fixtures::auth(issuer: $issuer);
        $sender = new ZitadelDPoPSender(DpopKeys::es256());
        $now = time();
        $token = new ZitadelAccessToken($issuer->sign([
            'iss' => $auth->config->issuer->value,
            'sub' => 'ada',
            'aud' => [$url],
            'client_id' => 'app',
            'iat' => $now,
            'exp' => $now + 60,
            'auth_time' => $now,
            'cnf' => ['jkt' => $sender->thumbprint],
        ], $now));
        $adapter = new ZitadelRequestAdapter(new Psr17Factory());
        $authenticator = new ZitadelBearerAuthenticator(
            $auth->resource(new ZitadelResourceUrl($url), proofs: [NonceChecker::create()]),
            $adapter,
            self::createStub(ZitadelUserFactoryInterface::class),
            self::createStub(Security::class),
            new Psr17Factory(),
        );
        $attempt = static function (?string $nonce) use ($sender, $token, $url): Request {
            $proven = $sender->prove(new PsrRequest('POST', $url), $token, $nonce);

            return Request::create($url, 'POST', server: [
                'HTTP_AUTHORIZATION' => $proven->getHeaderLine('Authorization'),
                'HTTP_DPOP' => $proven->getHeaderLine('DPoP'),
            ], content: 'order');
        };
        $first = $attempt(null);
        try {
            $authenticator->authenticate($first);
            self::fail('Passed without the nonce.');
        } catch (AuthenticationException $e) {
            $nonce = $authenticator->onAuthenticationFailure($first, $e)->headers->get('DPoP-Nonce');
        }
        self::assertNotNull($nonce);
        // A nonce that is halfway through its life comes back with the next one.
        $second = $attempt(NonceChecker::sealer()->seal('dpop-nonce', (string) (time() - 45)));
        $authenticator->authenticate($second);
        $headers = $second->attributes->get(ZitadelRequestAdapter::PROOF_HEADERS);
        self::assertIsArray($headers);
        self::assertArrayHasKey('DPoP-Nonce', $headers);
        self::assertSame('order', $second->getContent());
    }
}
