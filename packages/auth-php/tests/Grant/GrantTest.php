<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Grant;

use PHPUnit\Framework\Attributes\DataProvider;
use Psr\Http\Message\RequestInterface;
use Psr\Http\Message\ResponseInterface;
use Zitadel\Auth\Credential\ZitadelPublicCredential;
use Zitadel\Auth\Credential\ZitadelRefreshToken;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Credential\ZitadelSignedCredential;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelProofInvalidException;
use Zitadel\Auth\Failure\ZitadelRenewalRefusedException;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Grant\ZitadelAssertionGrant;
use Zitadel\Auth\Grant\ZitadelCodeGrant;
use Zitadel\Auth\Grant\ZitadelRefreshGrant;
use Zitadel\Auth\Grant\ZitadelRevocation;
use Zitadel\Auth\Grant\ZitadelServiceGrant;
use Zitadel\Auth\Grant\ZitadelTokenClient;
use Zitadel\Auth\Grant\ZitadelTokenRenewer;
use Zitadel\Auth\Grant\ZitadelTokenSet;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Internal\Base64Url;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Jose\ZitadelJwt;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Proof\ZitadelDPoPSender;
use Zitadel\Auth\Tests\AuthTestCase;
use Zitadel\Auth\Tests\DpopKeys;
use Zitadel\Auth\Tests\DpopServer;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

final class GrantTest extends AuthTestCase
{
    private const array REFRESH = [
        [
            'name' => 'renewed',
            'status' => 200,
            'body' => [
                'access_token' => 'new',
                'token_type' => 'Bearer',
                'expires_in' => 3600,
                'refresh_token' => 'r2',
            ],
            'error' => null,
        ],
        [
            'name' => 'invalid grant',
            'status' => 400,
            'body' => [
                'error' => 'invalid_grant',
            ],
            'error' => 'renewal_refused',
        ],
        [
            'name' => 'invalid request',
            'status' => 400,
            'body' => [
                'error' => 'invalid_request',
            ],
            'error' => 'renewal_refused',
        ],
        [
            'name' => 'invalid client',
            'status' => 401,
            'body' => [
                'error' => 'invalid_client',
            ],
            'error' => 'server_refused',
        ],
        [
            'name' => 'server error',
            'status' => 500,
            'body' => [],
            'error' => 'server_unavailable',
        ],
        [
            'name' => 'too many requests',
            'status' => 429,
            'body' => [],
            'error' => 'server_unavailable',
        ],
    ];

    /** @param \Closure(self): void $case */
    #[DataProvider('sendProvider')]
    public function testSend(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function sendProvider(): iterable
    {
        yield 'returns a token set with its expiry' => [static function (self $t): void {
            $set = $t->sendServiceGrant();

            self::assertSame('at', $set->accessToken->reveal());
            self::assertCount(2, $set->scopes);
        }];
        yield 'counts the expiry from now' => [static function (self $t): void {
            self::assertSame($t->clock->now()->getTimestamp() + 60, $t->sendServiceGrant()->expiresAt);
        }];
        foreach (['a string' => ['60', 60], 'a fraction' => [60.5, 60], 'zero' => [0, 0], 'null' => [null, 0]] as $name => [$expires, $after]) {
            yield 'takes the expiry as ' . $name => [static function (self $t) use ($expires, $after): void {
                $t->issuer->answer('/token', ['access_token' => 'at', 'token_type' => 'Bearer', 'expires_in' => $expires]);

                self::assertSame($t->clock->now()->getTimestamp() + $after, $t->auth()->tokenClient->send(new ZitadelServiceGrant())->expiresAt);
            }];
        }
        yield 'authenticates with basic credentials' => [static function (self $t): void {
            $t->sendServiceGrant();

            self::assertSame('Basic ' . base64_encode('app:client-secret'), array_last($t->issuer->requests)?->getHeaderLine('Authorization'));
        }];
        yield 'sends the client ID, the grant and the scopes' => [static function (self $t): void {
            $t->sendServiceGrant();

            self::assertSame(['grant_type' => 'client_credentials', 'scope' => 'a b'], $t->issuer->lastForm());
        }];
    }

    /**
     * @param array<string, string> $body
     * @param class-string<ZitadelAuthException> $expected
     */
    #[DataProvider('refusalsProvider')]
    public function testSendRefusals(array $body, int $status, string $expected, ?string $serverError): void
    {
        $this->issuer->answer('/token', $body, $status);
        try {
            $this->auth()->tokenClient->send(new ZitadelServiceGrant());
            self::fail('The answer was accepted.');
        } catch (ZitadelAuthException $e) {
            self::assertInstanceOf($expected, $e);
            self::assertSame($serverError, $e->serverError);
            self::assertStringNotContainsString('private detail', $e->getMessage());
        }
    }

    /** @return iterable<string, array{array<string, string>, int, class-string<ZitadelAuthException>, ?string}> */
    public static function refusalsProvider(): iterable
    {
        yield 'maps the answer another token type' => [['access_token' => 'at', 'token_type' => 'DPoP'], 200, ZitadelTokenInvalidException::class, null];
        yield 'maps the answer no token' => [['token_type' => 'Bearer'], 200, ZitadelTokenInvalidException::class, null];
        yield 'maps the answer a refused scope' => [['error' => 'invalid_scope', 'error_description' => 'private detail'], 400, ZitadelServerRefusedException::class, 'invalid_scope'];
        yield 'maps the answer a refused credential' => [['error' => 'invalid_client'], 401, ZitadelServerRefusedException::class, 'invalid_client'];
        yield 'maps the answer a server that is down' => [[], 500, ZitadelServerUnavailableException::class, null];
    }

    public function testRevoke(): void
    {
        new ZitadelRevocation($this->auth()->tokenClient)->revoke(new ZitadelRefreshToken('rt'));

        self::assertSame('/revoke', array_last($this->issuer->requests)?->getUri()->getPath());
        self::assertSame(['token' => 'rt', 'token_type_hint' => 'refresh_token'], $this->issuer->lastForm());
    }

    public function testIntrospectsTheToken(): void
    {
        $this->issuer->answer('/introspect', ['active' => true]);

        self::assertSame(['active' => true], $this->auth()->tokenClient->introspect('at'));
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('renewOnceForParallelCallersProvider')]
    public function testRenewOnceForParallelCallers(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function renewOnceForParallelCallersProvider(): iterable
    {
        yield 'renews once for parallel calls and keeps the result for late ones' => [static function (self $t): void {
            $t->issuer->answer('/token', ['access_token' => 'new', 'refresh_token' => 'next', 'token_type' => 'Bearer']);
            $renewer = $t->renewer();
            $sets = [];
            for ($i = 0; $i < 20; $i++) {
                $sets[] = $renewer->renew(new ZitadelRefreshGrant(new ZitadelRefreshToken('old')));
            }

            self::assertSame(['next'], array_values(array_unique(array_map(static fn(ZitadelTokenSet $s): ?string => $s->refreshToken?->reveal(), $sets))));
            self::assertCount(1, $t->tokenRequests());
        }];
        yield 'has the form and the key that all libraries share' => [static function (self $t): void {
            $t->issuer->answer('/token', ['access_token' => 'new', 'refresh_token' => 'next', 'token_type' => 'Bearer', 'expires_in' => 60]);
            $t->renewer()->renew(new ZitadelRefreshGrant(new ZitadelRefreshToken('old')));

            self::assertSame(
                ['RefreshToken' => 'next', 'Sets' => ['' => [
                    'AccessToken' => 'new',
                    'ExpiresAt' => gmdate('Y-m-d\TH:i:s\Z', $t->clock->now()->getTimestamp() + 60),
                    'IDToken' => '',
                    'Scopes' => null,
                ]]],
                Json::object(self::cacheSealer()->open('renewal', (string) $t->cache->get(self::cacheKey()))),
            );
        }];
        yield 'reads the cache entry of another library' => [static function (self $t): void {
            // A time with a fraction and an offset.
            $t->cache->put(self::cacheKey(), self::cacheSealer()->seal('renewal', Json::encode(['RefreshToken' => 'r2', 'Sets' => ['' => [
                'AccessToken' => 'theirs',
                'ExpiresAt' => '2030-01-02T04:04:05.123456789+01:00',
                'IDToken' => '',
                'Scopes' => ['a'],
            ]]])), 60);
            $set = $t->renewer()->renew(new ZitadelRefreshGrant(new ZitadelRefreshToken('old')));

            self::assertSame('theirs', $set->accessToken->reveal());
            self::assertSame(gmmktime(3, 4, 5, 1, 2, 2030), $set->expiresAt);
            self::assertSame('r2', $set->refreshToken?->reveal());
        }];
    }

    private static function cacheSealer(): ZitadelSealer
    {
        return new ZitadelSealer([new ZitadelSecret(str_repeat('s', 32))]);
    }

    private static function cacheKey(): string
    {
        return 'zitadel:renewal:' . Base64Url::encode(hash('sha256', 'old', true));
    }

    private function sendServiceGrant(): ZitadelTokenSet
    {
        $this->issuer->answer('/token', ['access_token' => 'at', 'token_type' => 'bearer', 'expires_in' => 60, 'scope' => 'a b']);

        return $this->auth()->tokenClient->send(new ZitadelServiceGrant([new ZitadelScope('a'), new ZitadelScope('b')]));
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('renewRefusedProvider')]
    public function testRenewRefused(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function renewRefusedProvider(): iterable
    {
        yield 'treats invalid_grant as a refused renewal' => [static function (self $t): void {
            $t->refusesTheRenewal('invalid_grant');
        }];
        yield 'treats invalid_request as a refused renewal' => [static function (self $t): void {
            $t->refusesTheRenewal('invalid_request');
        }];
        yield 'is unavailable, not refused, when the server is down' => [static function (self $t): void {
            $t->issuer->answer('/token', [], 503);
            $t->expectException(ZitadelServerUnavailableException::class);
            $t->renewer()->renew(new ZitadelRefreshGrant(new ZitadelRefreshToken('old')));
        }];
    }

    private function refusesTheRenewal(string $code): void
    {
        $this->issuer->answer('/token', ['error' => $code], 400);
        try {
            $this->renewer()->renew(new ZitadelRefreshGrant(new ZitadelRefreshToken('old')));
            self::fail('The refusal was ignored.');
        } catch (ZitadelRenewalRefusedException $e) {
            self::assertSame($code, $e->serverError);
        }
    }

    /** @return iterable<string, array{string}> */
    public static function refusedRenewalsProvider(): iterable
    {
        yield 'invalid grant' => ['invalid_grant'];
        yield 'invalid request' => ['invalid_request'];
    }


    /** @param \Closure(self): void $case */
    #[DataProvider('parametersCases')]
    public function testParameters(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function parametersCases(): iterable
    {
        yield 'of a code' => [static function (self $t): void {
            self::assertSame(
                ['grant_type' => 'authorization_code', 'code' => 'c', 'redirect_uri' => 'r', 'code_verifier' => 'v'],
                new ZitadelCodeGrant('c', 'r', 'v')->parameters(),
            );
        }];
        yield 'of a refresh token' => [static function (self $t): void {
            self::assertSame(
                ['grant_type' => 'refresh_token', 'refresh_token' => 'r'],
                new ZitadelRefreshGrant(new ZitadelRefreshToken('r'))->parameters(),
            );
        }];
        yield 'of a service' => [static function (self $t): void {
            self::assertSame(
                ['grant_type' => 'client_credentials', 'scope' => 'a'],
                new ZitadelServiceGrant([new ZitadelScope('a')])->parameters(),
            );
        }];
        yield 'of a service with a resource' => [static function (self $t): void {
            self::assertSame(
                ['grant_type' => 'client_credentials', 'resource' => 'https://a'],
                new ZitadelServiceGrant(resource: new ZitadelResourceUrl('https://a'))->parameters(),
            );
        }];
        yield 'of a refresh token with scopes' => [static function (self $t): void {
            self::assertSame(
                ['grant_type' => 'refresh_token', 'refresh_token' => 'r', 'scope' => 'a'],
                new ZitadelRefreshGrant(new ZitadelRefreshToken('r'), [new ZitadelScope('a')])->parameters(),
            );
        }];
        yield 'signs the subject and the audience into the assertion' => [static function (self $t): void {
            $fields = new ZitadelAssertionGrant($t->issuer->signer, new ZitadelUserId('u'), $t->issuer->issuer, $t->clock)->parameters();
            self::assertSame('urn:ietf:params:oauth:grant-type:jwt-bearer', $fields['grant_type'] ?? null);
            $claims = ZitadelJwt::parse(is_string($fields['assertion'] ?? null) ? $fields['assertion'] : '')->claims;
            self::assertSame('u', $claims->string('iss'));
            self::assertSame('u', $claims->string('sub'));
            self::assertSame($t->issuer->issuer->value, $claims->string('aud'));
        }];
        yield 'round trip the sealed form' => [static function (self $t): void {
            $set = ['access_token' => 'a', 'expires_at' => 5, 'refresh_token' => 'r', 'id_token' => 'i', 'scopes' => ['s']];
            self::assertSame($set, ZitadelTokenSet::fromArray($set)?->toArray());
        }];
        yield 'an empty token set is none' => [static function (self $t): void {
            self::assertNull(ZitadelTokenSet::fromArray([]));
        }];
    }

    public function testRenewTwoAPIsWithOneUseRefreshTokens(): void
    {
        // Each refresh token works once, and the access token names the API.
        $valid = 'r0';
        $used = 0;
        $factory = $this->factory;
        $this->transport = new \Zitadel\Auth\Testkit\ZitadelScriptedTransport(
            function (\Psr\Http\Message\RequestInterface $request) use (&$valid, &$used, $factory): \Psr\Http\Message\ResponseInterface {
                if ($request->getUri()->getPath() !== '/token') {
                    return $this->issuer->sendRequest($request);
                }
                parse_str((string) $request->getBody(), $form);
                $ok = ($form['refresh_token'] ?? null) === $valid;
                if ($ok) {
                    $valid = 'r' . ++$used;
                }
                $body = $ok
                    ? ['access_token' => $form['resource'] ?? '', 'token_type' => 'Bearer', 'refresh_token' => $valid]
                    : ['error' => 'invalid_grant'];

                return $factory->createResponse($ok ? 200 : 400)->withBody($factory->createStream(json_encode($body, JSON_THROW_ON_ERROR)));
            },
        );
        $renewer = $this->renewer();

        for ($i = 0; $i < 20; $i++) {
            $resource = ['https://a', 'https://b'][$i % 2];
            $set = $renewer->renew(new ZitadelRefreshGrant(new ZitadelRefreshToken('r0'), resource: new ZitadelResourceUrl($resource)));

            self::assertSame($resource, $set->accessToken->reveal());
        }
        self::assertSame(2, $used);
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function shared(): iterable
    {
        foreach (self::REFRESH as $case) {
            yield $case['name'] => [$case];
        }
    }

    /** @param array<string, mixed> $case */
    #[DataProvider('shared')]
    public function testRefreshVectors(array $case): void
    {
        $status = is_int($case['status']) ? $case['status'] : throw new \RuntimeException('The status of the vector is not a whole number.');
        $this->issuer->answer('/token', Json::map($case['body']) ?? [], $status);
        $error = null;
        try {
            $set = $this->renewer()->renew(new ZitadelRefreshGrant(new ZitadelRefreshToken('old')));
            self::assertSame('new', $set->accessToken->reveal());
        } catch (ZitadelAuthException $e) {
            $error = $e->errorCode->value;
        }

        self::assertSame($case['error'], $error);
    }

    private ?\Zitadel\Auth\Testkit\ZitadelScriptedTransport $transport = null;

    #[\Override]
    protected function http(): \Zitadel\Auth\Port\ZitadelHttpClient
    {
        return $this->transport === null ? parent::http() : \Zitadel\Auth\Port\ZitadelHttpClient::from($this->transport, $this->factory);
    }

    private function renewer(): ZitadelTokenRenewer
    {
        $auth = $this->auth();

        return new ZitadelTokenRenewer($auth->tokenClient, new ZitadelSealer([new ZitadelSecret(str_repeat('s', 32))]), $auth->services);
    }

    /** @return list<\Psr\Http\Message\RequestInterface> */
    private function tokenRequests(): array
    {
        return array_values(array_filter(
            $this->issuer->requests,
            static fn(\Psr\Http\Message\RequestInterface $r): bool => $r->getUri()->getPath() === '/token',
        ));
    }

    public function testSendsAProofTakesTheNonceAndKeepsItAlsoWithAnotherCredential(): void
    {
        $server = new DpopServer(static function (RequestInterface $request): ResponseInterface {
            $proof = DpopServer::proof($request);
            if ($proof->get('htm') !== 'POST' || !str_ends_with((string) $proof->string('htu'), '/token') || $proof->get('ath') !== null) {
                return DpopServer::json(['error' => 'invalid_dpop_proof'], 400);
            }

            return $proof->get('nonce') === 'n-1'
                ? DpopServer::json(['access_token' => 'at', 'token_type' => 'DPoP'])
                : DpopServer::json(['error' => 'use_dpop_nonce'], 400, ['DPoP-Nonce' => 'n-1']);
        });
        $client = $this->dpopClient($server);
        foreach ([2, 3] as $calls) {
            self::assertSame('at', $client->send(new ZitadelServiceGrant())->accessToken->reveal());
            self::assertCount($calls, $server->requests);
        }
        // Another credential keeps the binding.
        $client->withCredential(new ZitadelPublicCredential(new ZitadelClientId('other')))->send(new ZitadelServiceGrant());
        self::assertCount(4, $server->requests);
    }

    public function testRefusesABearerAnswer(): void
    {
        $server = new DpopServer(static fn(): ResponseInterface => DpopServer::json(['access_token' => 'at', 'token_type' => 'Bearer']));
        try {
            $this->dpopClient($server)->send(new ZitadelServiceGrant());
            self::fail('A bearer token was taken.');
        } catch (ZitadelProofInvalidException) {
            self::assertCount(1, $server->requests);
        }
        foreach ([[], ['EdDSA']] as $algorithms) {
            $silent = new DpopServer($server->answer);
            try {
                $this->dpopClient($silent, $algorithms)->send(new ZitadelServiceGrant());
                self::fail('The server does not accept the proofs.');
            } catch (ZitadelServerRefusedException) {
                self::assertCount(0, $silent->requests);
            }
        }
        // A server that keeps asking for a nonce gets one retry.
        $asking = new DpopServer(static fn(): ResponseInterface => DpopServer::json(['error' => 'use_dpop_nonce'], 400, ['DPoP-Nonce' => 'n']));
        try {
            $this->dpopClient($asking)->send(new ZitadelServiceGrant());
            self::fail('The server refused.');
        } catch (ZitadelServerRefusedException) {
            self::assertCount(2, $asking->requests);
        }
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('dpopTokenCalls')]
    public function testADPoPIntrospectionAndRevocation(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function dpopTokenCalls(): iterable
    {
        $calls = [
            'introspect' => static function (ZitadelTokenClient $client): void {
                $client->introspect('at');
            },
            'revoke' => static function (ZitadelTokenClient $client): void {
                $client->revoke('at');
            },
        ];
        foreach ($calls as $path => $call) {
            yield 'sends a proof on ' . $path => [static function (self $t) use ($path, $call): void {
                $server = new DpopServer(static fn(): ResponseInterface => DpopServer::json(['active' => true]));
                $call($t->dpopClient($server));

                self::assertCount(1, $server->requests);
                $proof = DpopServer::proof($server->requests[0]);
                self::assertSame('POST', $proof->get('htm'));
                self::assertSame($t->issuer->issuer->value . '/' . $path, $proof->get('htu'));
                self::assertNull($proof->get('ath'));
                self::assertNull($proof->get('nonce'));
                self::assertStringStartsNotWith('DPoP ', $server->requests[0]->getHeaderLine('Authorization'));
            }];
            yield 'tries ' . $path . ' once more with the nonce and a fresh client assertion' => [static function (self $t) use ($call): void {
                $server = new DpopServer(static fn(RequestInterface $request): ResponseInterface => DpopServer::proof($request)->get('nonce') === 'n-1'
                    ? DpopServer::json(['active' => true])
                    : DpopServer::json(['error' => 'use_dpop_nonce'], 400, ['DPoP-Nonce' => 'n-1']));
                $client = $t->dpopClient($server)->withCredential(new ZitadelSignedCredential(
                    DpopKeys::es256(),
                    new ZitadelClientId(self::CLIENT),
                    $t->issuer->issuer,
                    $t->clock,
                ));
                $call($client);

                self::assertCount(2, $server->requests);
                self::assertSame('n-1', DpopServer::proof($server->requests[1])->get('nonce'));
                self::assertNotSame(self::assertionOf($server->requests[0]), self::assertionOf($server->requests[1]));
                $call($client);
                self::assertCount(3, $server->requests);
            }];
            yield 'tries ' . $path . ' only once more' => [static function (self $t) use ($call): void {
                $server = new DpopServer(static fn(): ResponseInterface => DpopServer::json(
                    ['error' => 'use_dpop_nonce'],
                    400,
                    ['DPoP-Nonce' => bin2hex(random_bytes(8))],
                ));
                try {
                    $call($t->dpopClient($server));
                    self::fail('The server refused.');
                } catch (ZitadelServerRefusedException $e) {
                    self::assertSame('use_dpop_nonce', $e->serverError);
                    self::assertCount(2, $server->requests);
                }
            }];
            yield 'asks on ' . $path . ' a server that lists no algorithm' => [static function (self $t) use ($call): void {
                $server = new DpopServer(static fn(): ResponseInterface => DpopServer::json(['active' => true]));
                $call($t->dpopClient($server, []));

                self::assertCount(1, $server->requests);
                self::assertTrue($server->requests[0]->hasHeader('DPoP'));
            }];
            yield 'sends no proof on ' . $path . ' without DPoP' => [static function (self $t) use ($call): void {
                $server = new DpopServer(static fn(): ResponseInterface => DpopServer::json(['active' => true]));
                $auth = new ZitadelAuth(
                    $t->config(),
                    ZitadelHttpClient::from($server, $t->factory),
                    $t->cache,
                    new ZitadelAuthOptions(clock: $t->clock, serverMetadata: DpopServer::metadata($t->issuer->issuer)),
                );
                $call($auth->tokenClient);

                self::assertCount(1, $server->requests);
                self::assertFalse($server->requests[0]->hasHeader('DPoP'));
            }];
        }
    }

    private static function assertionOf(RequestInterface $request): string
    {
        parse_str((string) $request->getBody(), $form);
        $assertion = $form['client_assertion'] ?? null;
        self::assertIsString($assertion);

        return $assertion;
    }

    /** @param list<string> $algorithms */
    private function dpopClient(DpopServer $server, array $algorithms = ['ES256']): ZitadelTokenClient
    {
        $auth = new ZitadelAuth(
            $this->config(),
            ZitadelHttpClient::from($server, $this->factory),
            $this->cache,
            new ZitadelAuthOptions(
                clock: $this->clock,
                serverMetadata: DpopServer::metadata($this->issuer->issuer, $algorithms),
            ),
        );

        return new ZitadelTokenClient(
            $auth->services,
            $auth->discovery,
            new ZitadelPublicCredential(new ZitadelClientId(self::CLIENT)),
            ['issuer.example.com'],
            new ZitadelDPoPSender(DpopKeys::es256(), $this->clock),
        );
    }
}
