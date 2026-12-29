<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Metadata;

use Nyholm\Psr7\Response;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\Attributes\TestWith;
use Psr\Http\Client\ClientExceptionInterface;
use Psr\Http\Message\RequestInterface;
use Psr\Http\Message\ResponseInterface;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelIssuerMismatchException;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Metadata\ZitadelDiscovery;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Testkit\ZitadelScriptedTransport;
use Zitadel\Auth\Tests\AuthTestCase;

final class MetadataTest extends AuthTestCase
{
    private const string ISSUER = 'https://id.example.com';

    /** @var (\Closure(RequestInterface): ResponseInterface)|null */
    private ?\Closure $answer = null;

    private const array METADATA_CASES = [
        [
            'name' => 'v4',
            'issuer' => 'https://zitadel.example.com',
            'document' => [
                'issuer' => 'https://zitadel.example.com',
                'authorization_endpoint' => 'https://zitadel.example.com/oauth/v2/authorize',
                'token_endpoint' => 'https://zitadel.example.com/oauth/v2/token',
                'jwks_uri' => 'https://zitadel.example.com/oauth/v2/keys',
                'introspection_endpoint' => 'https://zitadel.example.com/oauth/v2/introspect',
                'end_session_endpoint' => 'https://zitadel.example.com/oidc/v1/end_session',
            ],
            'error' => null,
        ],
        [
            'name' => 'v5',
            'issuer' => 'https://zitadel.example.com/project',
            'document' => [
                'issuer' => 'https://zitadel.example.com/project',
                'authorization_endpoint' => 'https://zitadel.example.com/project/oauth/v2/authorize',
                'token_endpoint' => 'https://zitadel.example.com/project/oauth/v2/token',
                'jwks_uri' => 'https://zitadel.example.com/project/oauth/v2/keys',
                'authorization_response_iss_parameter_supported' => true,
                'client_id_metadata_document_supported' => true,
                'code_challenge_methods_supported' => [
                    'S256',
                ],
            ],
            'error' => null,
        ],
        [
            'name' => 'loopback',
            'issuer' => 'http://localhost:8080',
            'document' => [
                'issuer' => 'http://localhost:8080',
                'authorization_endpoint' => 'http://localhost:8080/oauth/v2/authorize',
                'token_endpoint' => 'http://localhost:8080/oauth/v2/token',
                'jwks_uri' => 'http://localhost:8080/oauth/v2/keys',
            ],
            'error' => null,
        ],
        [
            'name' => 'trailing slash in the document',
            'issuer' => 'https://zitadel.example.com',
            'document' => [
                'issuer' => 'https://zitadel.example.com/',
                'authorization_endpoint' => 'https://zitadel.example.com//oauth/v2/authorize',
                'token_endpoint' => 'https://zitadel.example.com//oauth/v2/token',
                'jwks_uri' => 'https://zitadel.example.com//oauth/v2/keys',
            ],
            'error' => 'issuer_mismatch',
        ],
        [
            'name' => 'trailing slash in the configured issuer',
            'issuer' => 'https://zitadel.example.com/',
            'document' => [
                'issuer' => 'https://zitadel.example.com',
                'authorization_endpoint' => 'https://zitadel.example.com/oauth/v2/authorize',
                'token_endpoint' => 'https://zitadel.example.com/oauth/v2/token',
                'jwks_uri' => 'https://zitadel.example.com/oauth/v2/keys',
            ],
            'error' => 'config_invalid',
        ],
        [
            'name' => 'other issuer',
            'issuer' => 'https://zitadel.example.com',
            'document' => [
                'issuer' => 'https://other.example.com',
                'authorization_endpoint' => 'https://other.example.com/oauth/v2/authorize',
                'token_endpoint' => 'https://other.example.com/oauth/v2/token',
                'jwks_uri' => 'https://other.example.com/oauth/v2/keys',
            ],
            'error' => 'issuer_mismatch',
        ],
        [
            'name' => 'plain endpoint',
            'issuer' => 'https://zitadel.example.com',
            'document' => [
                'issuer' => 'https://zitadel.example.com',
                'authorization_endpoint' => 'https://zitadel.example.com/oauth/v2/authorize',
                'token_endpoint' => 'http://zitadel.example.com/token',
                'jwks_uri' => 'https://zitadel.example.com/oauth/v2/keys',
            ],
            'error' => 'server_refused',
        ],
        [
            'name' => 'not an object',
            'issuer' => 'https://zitadel.example.com',
            'document' => [
                1,
            ],
            'error' => 'server_refused',
        ],
    ];

    #[DataProvider('documents')]
    public function testDiscoverCachesAndFallsBack(string $name): void
    {
        $this->issuer->answer('/.well-known/openid-configuration', [], 404);
        $this->issuer->answer('/.well-known/' . $name, [
            'issuer' => $this->issuer->issuer->value,
            'token_endpoint' => $this->issuer->issuer->value . '/token',
            'authorization_response_iss_parameter_supported' => true,
        ]);
        $discovery = new ZitadelDiscovery($this->issuer->issuer, $this->http(), $this->cache, clock: $this->clock);
        $sent = null;
        for ($i = 0; $i < 2; $i++) {
            $metadata = $discovery->metadata();

            self::assertSame('/token', $metadata->endpoint('token_endpoint')->getPath());
            self::assertTrue($metadata->sendsIssuerInAnswer());
            $sent ??= count($this->issuer->requests);
        }
        self::assertCount($sent ?? 0, $this->issuer->requests);
    }

    /** @return iterable<string, array{string}> */
    public static function documents(): iterable
    {
        yield 'the OpenID document' => ['openid-configuration'];
        yield 'the OAuth document' => ['oauth-authorization-server'];
    }

    /** @param class-string<ZitadelAuthException> $expected */
    #[DataProvider('refusedDocuments')]
    public function testParseRefusals(string $body, string $expected): void
    {
        $this->expectException($expected);
        $this->serving($body === '' ? 404 : 200, $body)->metadata();
    }

    /** @return iterable<string, array{string, class-string<ZitadelAuthException>}> */
    public static function refusedDocuments(): iterable
    {
        yield 'another issuer' => ['{"issuer":"https://other.example.com"}', ZitadelIssuerMismatchException::class];
        yield 'an endpoint without TLS' => ['{"issuer":"https://id.example.com","token_endpoint":"http://evil.example"}', ZitadelServerRefusedException::class];
        yield 'no JSON' => ['nope', ZitadelServerRefusedException::class];
        yield 'not found' => ['', ZitadelServerRefusedException::class];
    }

    #[TestWith(['localhost', true])]
    #[TestWith(['127.0.0.1', true])]
    #[TestWith(['[::1]', true])]
    #[TestWith(['127.0.0.2', false])]
    #[TestWith(['app.localhost', false])]
    public function testHttpIsTakenOnlyOnLoopback(string $host, bool $accepted): void
    {
        if (!$accepted) {
            $this->expectException(ZitadelConfigInvalidException::class);
        }

        self::assertSame('http://' . $host . '/', (string) new ZitadelIssuer('http://' . $host . '/'));
    }

    public function testTheCachedDocumentIsTheDocumentOfTheServer(): void
    {
        $document = '{"issuer":"https://id.example.com","token_endpoint":"https://id.example.com/token","jwks_uri":"https://id.example.com/keys"}';
        $discovery = new ZitadelDiscovery(
            new ZitadelIssuer(self::ISSUER),
            ZitadelHttpClient::from(new ZitadelScriptedTransport(static fn(): Response => new Response(200, [], $document)), $this->factory),
            $this->cache,
            clock: $this->clock,
        );
        $discovery->metadata();
        $stored = $this->cache->get('zitadel:metadata:' . self::ISSUER);
        self::assertIsString($stored);

        self::assertSame(Json::object($document), Json::object($stored)['document'] ?? null);
    }

    public function testANetworkFailureIsUnavailable(): void
    {
        $server = new ZitadelScriptedTransport(static function (): ResponseInterface {
            throw new class ('offline') extends \RuntimeException implements ClientExceptionInterface {};
        });
        $discovery = new ZitadelDiscovery(new ZitadelIssuer(self::ISSUER), ZitadelHttpClient::from($server, $this->factory), $this->cache, clock: $this->clock);
        $this->expectException(ZitadelServerUnavailableException::class);

        $discovery->metadata();
    }

    public function testAnOldCopyIsNotWaitedForWhileAnotherCallerRetries(): void
    {
        $server = new ZitadelScriptedTransport(static fn(): Response => new Response(200, [], '{"issuer":"https://id.example.com","token_endpoint":"https://id.example.com/token"}'));
        $discovery = new ZitadelDiscovery(new ZitadelIssuer(self::ISSUER), ZitadelHttpClient::from($server, $this->factory), $this->cache, clock: $this->clock);
        $discovery->metadata();
        $this->clock->advance(3601);
        $this->cache->put('zitadel:metadata-retry:' . self::ISSUER, '1', 30);
        $asked = count($server->requests);

        self::assertSame(self::ISSUER, $discovery->metadata()->issuer->value);
        self::assertCount($asked, $server->requests);
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('documentRoundTripCases')]
    public function testDocumentRoundTrip(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function documentRoundTripCases(): iterable
    {
        yield 'keeps every value' => [static function (self $t): void {
            $document = '{"issuer":"https://id.example.com","token_endpoint":"https://id.example.com/token","jwks_uri":"https://id.example.com/keys","scopes_supported":["openid"]}';
            $metadata = $t->serving(200, $document)->metadata();

            self::assertSame($document, json_encode($metadata->values, JSON_UNESCAPED_SLASHES | JSON_THROW_ON_ERROR));
        }];
        yield 'gives an endpoint' => [static function (self $t): void {
            $document = '{"issuer":"https://id.example.com","token_endpoint":"https://id.example.com/token","jwks_uri":"https://id.example.com/keys","scopes_supported":["openid"]}';
            $metadata = $t->serving(200, $document)->metadata();

            self::assertSame('https://id.example.com/token', $metadata->endpoint('token_endpoint')->toString());
            self::assertTrue($metadata->has('token_endpoint'));
        }];
        yield 'says nothing of the issuer in the answer' => [static function (self $t): void {
            $document = '{"issuer":"https://id.example.com","token_endpoint":"https://id.example.com/token","jwks_uri":"https://id.example.com/keys","scopes_supported":["openid"]}';
            $metadata = $t->serving(200, $document)->metadata();

            self::assertFalse($metadata->sendsIssuerInAnswer());
        }];
        yield 'gives a list' => [static function (self $t): void {
            $document = '{"issuer":"https://id.example.com","token_endpoint":"https://id.example.com/token","jwks_uri":"https://id.example.com/keys","scopes_supported":["openid"]}';
            $metadata = $t->serving(200, $document)->metadata();

            self::assertSame(['openid'], $metadata->strings('scopes_supported'));
        }];
        yield 'refuses a missing endpoint' => [static function (self $t): void {
            $document = '{"issuer":"https://id.example.com","token_endpoint":"https://id.example.com/token","jwks_uri":"https://id.example.com/keys","scopes_supported":["openid"]}';
            $metadata = $t->serving(200, $document)->metadata();

            $t->expectException(ZitadelServerRefusedException::class);
            $metadata->endpoint('end_session_endpoint');
        }];
    }

    /** @return iterable<string, array{string}> */
    public static function shared(): iterable
    {
        foreach (self::METADATA_CASES as $case) {
            yield $case['name'] => [$case['name']];
        }
    }

    #[DataProvider('shared')]
    public function testMetadataVectors(string $name): void
    {
        foreach (self::METADATA_CASES as $case) {
            if ($case['name'] !== $name) {
                continue;
            }
            $error = null;
            try {
                $this->serving(200, json_encode($case['document'], JSON_THROW_ON_ERROR), $case['issuer'])->metadata();
            } catch (ZitadelAuthException $e) {
                $error = $e->errorCode->value;
            }

            self::assertSame($case['error'], $error);
        }
    }

    #[DataProvider('outages')]
    public function testAServerThatIsDownIsNotARefusal(int $first, int $second): void
    {
        $this->issuer->answer('/.well-known/openid-configuration', [], $first);
        $this->issuer->answer('/.well-known/oauth-authorization-server', [], $second);
        try {
            new ZitadelDiscovery($this->issuer->issuer, $this->http(), $this->cache, clock: $this->clock)->metadata();
            self::fail('The outage was ignored.');
        } catch (ZitadelServerUnavailableException $e) {
            self::assertNull($e->serverError);
        }
    }

    /** @return iterable<string, array{int, int}> */
    public static function outages(): iterable
    {
        yield 'openid-configuration' => [503, 404];
        yield 'oauth-authorization-server' => [404, 503];
        yield 'status 500' => [500, 404];
    }

    private function serving(int $status, string $body, string $issuer = 'https://id.example.com'): ZitadelDiscovery
    {
        $http = ZitadelHttpClient::from(new ZitadelScriptedTransport(static fn(): Response => new Response($status, [], $body)), $this->factory);

        return new ZitadelDiscovery(new ZitadelIssuer($issuer), $http, new ZitadelMemoryCache());
    }

    /** @param \Closure(): (\Closure(RequestInterface): Response) $failure */
    #[DataProvider('temporaryFailures')]
    public function testOldCopyIsUsedAndTheServerAskedAgainAfterThirtySeconds(\Closure $failure): void
    {
        [$discovery, $server] = $this->expired();
        $this->answer = $failure();
        self::assertSame(self::ISSUER, $discovery->metadata()->issuer->value);
        $asked = count($server->requests);
        $this->clock->advance(29);
        $discovery->metadata();
        self::assertCount($asked, $server->requests);
        $this->clock->advance(1);
        $this->answer = null;
        $discovery->metadata();
        self::assertCount($asked + 1, $server->requests);
    }

    /** @return iterable<string, array{\Closure(): (\Closure(RequestInterface): Response)}> */
    public static function temporaryFailures(): iterable
    {
        yield 'status 503' => [static fn(): \Closure => static fn(): Response => new Response(503)];
        yield 'status 429' => [static fn(): \Closure => static fn(): Response => new Response(429)];
        yield 'no connection' => [static fn(): \Closure => static function (): Response {
            throw new class ('offline') extends \RuntimeException implements ClientExceptionInterface {};
        }];
    }

    /** @param class-string<ZitadelAuthException> $expected */
    #[DataProvider('invalidAnswers')]
    public function testOldCopyIsDroppedOnAnInvalidAnswer(int $status, string $body, string $expected): void
    {
        [$discovery, $server] = $this->expired();
        $this->answer = static fn(): Response => new Response($status, [], $body);
        try {
            $discovery->metadata();
            self::fail('The invalid answer was taken.');
        } catch (ZitadelAuthException $e) {
            self::assertInstanceOf($expected, $e);
        }
        $this->answer = static fn(): Response => new Response(503);
        $this->expectException(ZitadelServerUnavailableException::class);
        $discovery->metadata();
    }

    /** @return iterable<string, array{int, string, class-string<ZitadelAuthException>}> */
    public static function invalidAnswers(): iterable
    {
        yield 'another issuer' => [200, '{"issuer":"x"}', ZitadelIssuerMismatchException::class];
        yield 'no JSON' => [200, '<html>', ZitadelServerRefusedException::class];
        yield 'status 404' => [404, '', ZitadelServerRefusedException::class];
    }

    public function testThereIsNoOldCopyAfterADay(): void
    {
        [$discovery, $server] = $this->expired();
        $this->clock->advance(86_400 - 3601);
        $this->answer = static fn(): Response => new Response(503);
        $this->expectException(ZitadelServerUnavailableException::class);
        $discovery->metadata();
    }

    public function testThereIsNoOldCopyAtTheFirstLoad(): void
    {
        $this->expectException(ZitadelServerUnavailableException::class);
        $this->serving(503, '')->metadata();
    }

    public function testAFailingCacheCountsAsEmptyAndTakesNothing(): void
    {
        $server = new ZitadelScriptedTransport(static fn(): ResponseInterface => new Response(
            200,
            [],
            '{"issuer":"https://id.example.com","token_endpoint":"https://id.example.com/token"}',
        ));
        $cache = self::createStub(ZitadelCacheInterface::class);
        $cache->method('get')->willThrowException(new \RuntimeException('down'));
        $cache->method('put')->willThrowException(new \RuntimeException('down'));
        $cache->method('addIfAbsent')->willThrowException(new \RuntimeException('down'));
        $discovery = new ZitadelDiscovery(new ZitadelIssuer(self::ISSUER), ZitadelHttpClient::from($server, $this->factory), $cache);
        $discovery->metadata();
        self::assertSame(self::ISSUER, $discovery->metadata()->issuer->value);
        self::assertCount(2, $server->requests);
    }

    #[DataProvider('unreadableEntries')]
    public function testAnUnreadableCacheEntryIsReadAgain(string $entry): void
    {
        $server = new ZitadelScriptedTransport(static fn(): ResponseInterface => new Response(
            200,
            [],
            '{"issuer":"https://id.example.com","token_endpoint":"https://id.example.com/token"}',
        ));
        $this->cache->put('zitadel:metadata:' . self::ISSUER, $entry, 60);
        $discovery = new ZitadelDiscovery(new ZitadelIssuer(self::ISSUER), ZitadelHttpClient::from($server, $this->factory), $this->cache, clock: $this->clock);

        self::assertSame(self::ISSUER, $discovery->metadata()->issuer->value);
        self::assertCount(1, $server->requests);
    }

    /** @return iterable<string, array{string}> */
    public static function unreadableEntries(): iterable
    {
        yield 'not JSON' => ['not JSON'];
        yield 'another issuer' => ['{"until":9999999999,"document":{"issuer":"x"}}'];
    }

    /** @return array{ZitadelDiscovery, ZitadelScriptedTransport} */
    private function expired(): array
    {
        $server = new ZitadelScriptedTransport(fn(RequestInterface $request): ResponseInterface => $this->answer === null
            ? new Response(200, [], '{"issuer":"https://id.example.com","token_endpoint":"https://id.example.com/token"}')
            : ($this->answer)($request));
        $discovery = new ZitadelDiscovery(
            new ZitadelIssuer(self::ISSUER),
            ZitadelHttpClient::from($server, $this->factory),
            new ZitadelMemoryCache(clock: $this->clock),
            clock: $this->clock,
        );
        $discovery->metadata();
        $this->clock->advance(3601);

        return [$discovery, $server];
    }
}
