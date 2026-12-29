<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Guard;

use Nyholm\Psr7\Response;
use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\Attributes\DataProvider;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Dialect\ZitadelExpectation;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Failure\ZitadelChallenge;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelProblem;
use Zitadel\Auth\Guard\ZitadelAllGuards;
use Zitadel\Auth\Guard\ZitadelGuardInterface;
use Zitadel\Auth\Guard\ZitadelGuardMiddleware;
use Zitadel\Auth\Guard\ZitadelProceed;
use Zitadel\Auth\Guard\ZitadelRefuse;
use Zitadel\Auth\Guard\ZitadelRejectGuard;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Internal\RefuseAll;
use Zitadel\Auth\Login\ZitadelRedirect;
use Zitadel\Auth\Session\ZitadelCookie;
use Zitadel\Auth\Tests\AuthTestCase;

final class GuardTest extends AuthTestCase
{
    /** @param \Closure(self): void $case */
    #[DataProvider('resultsCases')]
    public function testResults(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function resultsCases(): iterable
    {
        yield 'proceed adds its headers' => [static function (self $t): void {
            $proceed = $t->serve($t->fixed(new ZitadelProceed(headers: ['X-Checked' => '1'])));

            self::assertSame(299, $proceed->getStatusCode());
            self::assertSame('1', $proceed->getHeaderLine('X-Checked'));
        }];
        yield 'proceed has no principal and no cookie by itself' => [static function (self $t): void {
            self::assertNull(new ZitadelProceed()->principal);
            self::assertSame([], new ZitadelProceed()->cookies);
        }];
        yield 'refuse all' => [static function (self $t): void {
            self::assertSame(403, $t->serve(new RefuseAll())->getStatusCode());
        }];
        yield 'no guard' => [static function (self $t): void {
            self::assertSame(403, $t->serve(new ZitadelAllGuards())->getStatusCode());
        }];
        yield 'refusal with its headers' => [static function (self $t): void {
            $refused = $t->serve($t->fixed(new ZitadelRefuse(403, ZitadelErrorCode::PermissionMissing, headers: ['X-A' => 'b'])));

            self::assertSame(403, $refused->getStatusCode());
            self::assertSame('b', $refused->getHeaderLine('X-A'));
        }];
        yield 'a refusal with a success status is a server error' => [static function (self $t): void {
            $response = $t->serve($t->fixed(new ZitadelRefuse(200, ZitadelErrorCode::PermissionMissing)));

            self::assertSame(500, $response->getStatusCode());
        }];
        yield 'refusal with a challenge and a problem' => [static function (self $t): void {
            $problem = $t->serve($t->fixed(new ZitadelRefuse(
                409,
                ZitadelErrorCode::TryAgain,
                new ZitadelChallenge('Bearer', ['error' => 'invalid_token']),
                new ZitadelProblem('about:blank', 'no', 409),
            )));

            self::assertSame(409, $problem->getStatusCode());
            self::assertSame('Bearer error="invalid_token"', $problem->getHeaderLine('WWW-Authenticate'));
            self::assertSame('application/problem+json', $problem->getHeaderLine('Content-Type'));
        }];
        yield 'refusal with several challenges' => [static function (self $t): void {
            $refused = $t->serve($t->fixed(new ZitadelRefuse(
                401,
                ZitadelErrorCode::LoginRequired,
                new ZitadelChallenge(),
                alternatives: [new ZitadelChallenge('DPoP')],
            )));

            self::assertSame(['Bearer', 'DPoP'], $refused->getHeader('WWW-Authenticate'));
        }];
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('bearerTokenCases')]
    public function testBearerToken(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function bearerTokenCases(): iterable
    {
        yield 'a service token passes' => [static function (self $t): void {
            $guard = $t->serviceGuard();

            self::assertInstanceOf(ZitadelProceed::class, $guard->decide($t->request()->withHeader('Authorization', 'bearer ' . $t->serviceToken())));
        }];
        yield 'empty token' => [static function (self $t): void {
            $result = $t->serviceGuard()->decide($t->request()->withHeader('Authorization', 'Bearer '));

            self::assertInstanceOf(ZitadelRefuse::class, $result);
            self::assertSame(400, $result->status);
            self::assertSame('Bearer error="invalid_request"', $result->challenge?->toHeader());
        }];
        yield 'two words' => [static function (self $t): void {
            $result = $t->serviceGuard()->decide($t->request()->withHeader('Authorization', 'Bearer a b'));

            self::assertInstanceOf(ZitadelRefuse::class, $result);
            self::assertSame(400, $result->status);
            self::assertSame('Bearer error="invalid_request"', $result->challenge?->toHeader());
        }];
        yield 'a list' => [static function (self $t): void {
            $result = $t->serviceGuard()->decide($t->request()->withHeader('Authorization', 'Bearer a,b'));

            self::assertInstanceOf(ZitadelRefuse::class, $result);
            self::assertSame(400, $result->status);
            self::assertSame('Bearer error="invalid_request"', $result->challenge?->toHeader());
        }];
        yield 'two headers' => [static function (self $t): void {
            $token = $t->serviceToken();
            $result = $t->serviceGuard()->decide($t->request()->withHeader('Authorization', 'Bearer ' . $token)->withAddedHeader('Authorization', 'Bearer ' . $token));

            self::assertInstanceOf(ZitadelRefuse::class, $result);
            self::assertSame(400, $result->status);
            self::assertSame('Bearer error="invalid_request"', $result->challenge?->toHeader());
        }];
        yield 'a token in the query' => [static function (self $t): void {
            $token = $t->serviceToken();
            $result = $t->serviceGuard()->decide($t->request(query: ['access_token' => $token]));

            self::assertInstanceOf(ZitadelRefuse::class, $result);
            self::assertSame(400, $result->status);
            self::assertSame('Bearer error="invalid_request"', $result->challenge?->toHeader());
        }];
        yield 'a bound token without a proof' => [static function (self $t): void {
            $result = $t->serviceGuard()->decide($t->request()->withHeader('Authorization', 'Bearer ' . $t->serviceToken(['cnf' => ['jkt' => 'x']])));

            self::assertInstanceOf(ZitadelRefuse::class, $result);
            self::assertSame(401, $result->status);
            self::assertSame('Bearer error="invalid_token"', $result->challenge?->toHeader());
        }];
        yield 'no JWT' => [static function (self $t): void {
            $result = $t->serviceGuard()->decide($t->request()->withHeader('Authorization', 'Bearer ' . 'x.y.z'));

            self::assertInstanceOf(ZitadelRefuse::class, $result);
            self::assertSame(401, $result->status);
            self::assertSame('Bearer error="invalid_token"', $result->challenge?->toHeader());
        }];
        yield 'the issuer is down' => [static function (self $t): void {
            $token = $t->serviceToken();
            $t->issuer->answer('/.well-known/openid-configuration', [], 503);
            $down = $t->serviceGuard()->decide($t->request()->withHeader('Authorization', 'Bearer ' . $token));

            self::assertInstanceOf(ZitadelRefuse::class, $down);
            self::assertSame(503, $down->status);
        }];
        yield 'another scheme' => [static function (self $t): void {
            $basic = $t->serviceGuard()->decide($t->request()->withHeader('Authorization', 'Basic abc'));

            self::assertInstanceOf(ZitadelRefuse::class, $basic);
            self::assertSame(401, $basic->status);
            self::assertSame(ZitadelErrorCode::LoginRequired, $basic->errorCode);
        }];
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('rejectConfigurationCases')]
    public function testRejectConfiguration(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function rejectConfigurationCases(): iterable
    {
        yield 'service without expectation' => [static function (self $t): void {
            try {
                new ZitadelRejectGuard($t->auth()->verifiers->local(), [ZitadelPrincipalKind::Service]);
                self::fail('The guard was built.');
            } catch (ZitadelConfigInvalidException $e) {
                self::assertStringContainsString('callers', $e->getMessage());
            }
        }];
        yield 'no callers' => [static function (self $t): void {
            try {
                new ZitadelRejectGuard($t->auth()->verifiers->local(), []);
                self::fail('The guard was built.');
            } catch (ZitadelConfigInvalidException $e) {
                self::assertStringContainsString('callers', $e->getMessage());
            }
        }];
        yield 'no token' => [static function (self $t): void {
            $result = $t->auth()->guards->reject()->decide($t->request());

            self::assertInstanceOf(ZitadelRefuse::class, $result);
            self::assertSame(401, $result->status);
            self::assertSame('Bearer', $result->challenge?->toHeader());
        }];
        yield 'a caller of another kind' => [static function (self $t): void {
            $users = new ZitadelRejectGuard($t->auth()->verifiers->local(), [ZitadelPrincipalKind::User], $t->expectation());
            $result = $users->decide($t->request()->withHeader('Authorization', 'Bearer ' . $t->serviceToken()));

            self::assertInstanceOf(ZitadelRefuse::class, $result);
            self::assertSame(403, $result->status);
        }];
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('aRefusalHasNoBodyWithoutProblemDetailsCases')]
    public function testARefusalHasNoBodyWithoutProblemDetails(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function aRefusalHasNoBodyWithoutProblemDetailsCases(): iterable
    {
        yield 'a refusal' => [static function (self $t): void {
            $response = new ZitadelRefuse(403, ZitadelErrorCode::PermissionMissing)->toResponse($t->factory, $t->factory);

            self::assertSame(403, $response->getStatusCode());
            self::assertSame('', (string) $response->getBody());
        }];
        yield 'the reject guard' => [static function (self $t): void {
            self::assertSame('', (string) $t->serve($t->auth()->guards->reject())->getBody());
        }];
    }

    private function serviceGuard(): ZitadelGuardInterface
    {
        return $this->auth()->guards->reject([ZitadelPrincipalKind::Service], $this->expectation());
    }

    /** @param array<string, mixed> $claims */
    private function serviceToken(array $claims = []): string
    {
        return $this->issuer->sign(['aud' => 'api', 'sub' => 'svc', 'client_id' => 'svc', ...$claims], $this->clock->now()->getTimestamp());
    }

    private function expectation(): ZitadelExpectation
    {
        return new ZitadelExpectation($this->issuer->issuer, [new ZitadelAudience('api')]);
    }

    private function fixed(ZitadelProceed|ZitadelRefuse $result): ZitadelGuardInterface
    {
        return new readonly class ($result) implements ZitadelGuardInterface {
            public function __construct(private ZitadelProceed|ZitadelRefuse $result) {}

            #[\Override]
            public function decide(ServerRequestInterface $request): ZitadelProceed|ZitadelRefuse
            {
                return $this->result;
            }
        };
    }

    private function serve(ZitadelGuardInterface $guard): ResponseInterface
    {
        $handler = new class implements RequestHandlerInterface {
            public function handle(ServerRequestInterface $request): ResponseInterface
            {
                return new Response(299);
            }
        };

        return new ZitadelGuardMiddleware($guard, $this->http())->process(new ServerRequest('GET', '/'), $handler);
    }

    public function testABearerTokenIsNotADPoPToken(): void
    {
        $request = new ServerRequest('GET', '/', ['Authorization' => 'DPoP ' . $this->serviceToken()]);

        $result = $this->serviceGuard()->decide($request);

        self::assertInstanceOf(ZitadelRefuse::class, $result);
        self::assertSame(401, $result->status);
        self::assertSame('Bearer error="invalid_token"', $result->challenge?->toHeader());
    }

    public function testAResultThatPassesCanAddHeaders(): void
    {
        $response = $this->serve($this->fixed(new ZitadelProceed(headers: ['DPoP-Nonce' => 'n'])));

        self::assertSame(299, $response->getStatusCode());
        self::assertSame('n', $response->getHeaderLine('DPoP-Nonce'));
    }

    public function testCookiesAreSecureExceptOnTheOwnMachine(): void
    {
        $cookie = new ZitadelCookie('a', '1', null, secure: false);
        $hosts = [
            'app.example.com' => true, 'localhost.evil.example' => true, '10.0.0.2:8080' => true,
            'localhost:3000' => false, '127.0.0.1' => false, '[::1]:8080' => false, 'app.localhost' => false,
        ];
        $results = [
            'session' => new ZitadelProceed(cookies: [$cookie]),
            'redirect' => new ZitadelRedirect(new \Uri\Rfc3986\Uri('/'), [$cookie]),
            'refusal' => new ZitadelRefuse(401, ZitadelErrorCode::LoginRequired, cookies: [$cookie]),
        ];
        $handler = self::createStub(RequestHandlerInterface::class);
        $handler->method('handle')->willReturn(new Response(200));
        foreach ($hosts as $host => $secure) {
            foreach ($results as $name => $result) {
                $guard = self::createStub(ZitadelGuardInterface::class);
                $guard->method('decide')->willReturn($result);
                $request = new ServerRequest('GET', '/', ['Host' => $host]);
                $set = new ZitadelGuardMiddleware($guard, $this->http())->process($request, $handler)->getHeaderLine('Set-Cookie');

                self::assertSame($secure, str_contains($set, '; Secure'), $host . ' ' . $name);
            }
        }
        self::assertFalse($cookie->secure);
    }
}
