<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Resource;

use Nyholm\Psr7\Request;
use Nyholm\Psr7\Response;
use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\Attributes\DataProvider;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Guard\ZitadelGuardMiddleware;
use Zitadel\Auth\Guard\ZitadelProceed;
use Zitadel\Auth\Guard\ZitadelRefuse;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Jose\ZitadelPemSigner;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Proof\ZitadelDPoPChecker;
use Zitadel\Auth\Proof\ZitadelDPoPSender;
use Zitadel\Auth\Proof\ZitadelHttpSignatureChecker;
use Zitadel\Auth\Proof\ZitadelHttpSignatureSender;
use Zitadel\Auth\Proof\ZitadelProofCheckerInterface;
use Zitadel\Auth\Proof\ZitadelReplayGuard;
use Zitadel\Auth\Resource\ZitadelLocalVerifier;
use Zitadel\Auth\Resource\ZitadelProtectedResource;
use Zitadel\Auth\Resource\ZitadelRemoteVerifier;
use Zitadel\Auth\Testkit\ZitadelFakeIssuer;
use Zitadel\Auth\Tests\AuthTestCase;
use Zitadel\Auth\Tests\DpopKeys;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

final class ResourceTest extends AuthTestCase
{
    private const string API = 'https://api.example.com';

    #[\Override]
    protected function setUp(): void
    {
        parent::setUp();
        // The tokens of its users are of the time of this clock.
        $this->issuer = new ZitadelFakeIssuer($this->factory, $this->factory, clock: $this->clock);
    }

    public function testReadsTheKeysOfThatIssuerAndAsksNoOther(): void
    {
        $auth = new ZitadelAuth(
            new ZitadelAuthConfig(new ZitadelIssuer('https://app.example.net'), new ZitadelClientId('app')),
            $this->http(),
            $this->cache,
            new ZitadelAuthOptions(clock: $this->clock),
        );
        $resource = $auth->resource(new ZitadelResourceUrl('https://orders.example.com'), issuer: $this->issuer->issuer);
        $token = $this->issuer->token($this->issuer->user('ada'), 'https://orders.example.com');

        self::assertSame('ada', $resource->verify($token)->id->value);
        foreach ($this->issuer->requests as $request) {
            self::assertSame('issuer.example.com', $request->getUri()->getHost());
        }
    }

    #[DataProvider('guardCases')]
    public function testGuard(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function guardCases(): iterable
    {
        $rows = [
            'valid' => ['plain', ['good'], 200, ''],
            'role and scope' => ['scoped', ['good'], 200, ''],
            'none' => ['plain', [], 401, 'Bearer resource_metadata='],
            'two headers' => ['plain', ['good', 'good'], 400, 'invalid_request'],
            'opaque' => ['plain', ['opaque'], 401, 'invalid_token'],
            'other audience' => ['plain', ['elsewhere'], 401, 'invalid_token'],
            'scope' => ['write', ['good'], 403, 'insufficient_scope'],
            'role' => ['admin', ['good'], 403, ''],
            'service' => ['plain', ['job'], 403, ''],
        ];
        foreach ($rows as $name => $row) {
            yield $name => [static function (self $t) use ($row): void {
                $t->decides(...$row);
            }];
        }
        yield 'a token in the query too' => [static function (self $t): void {
            $request = $t->request(query: ['access_token' => 'x'])->withHeader('Authorization', $t->header('good'));
            self::assertSame(400, $t->resource()->decide($request)->status ?? 0);
        }];
        yield 'services when they are callers' => [static function (self $t): void {
            $services = $t->auth()->resource(new ZitadelResourceUrl(self::API), callers: [ZitadelPrincipalKind::User, ZitadelPrincipalKind::Service]);
            self::assertInstanceOf(ZitadelProceed::class, $services->decide($t->call([$t->header('job')])));
        }];
        yield 'problem details' => [static function (self $t): void {
            $problem = $t->auth()->resource(new ZitadelResourceUrl(self::API), problemDetails: true)->decide($t->call([]));
            self::assertInstanceOf(ZitadelRefuse::class, $problem);
            self::assertSame('application/problem+json', $problem->toResponse($t->factory, $t->factory)->getHeaderLine('Content-Type'));
        }];
        yield 'a login server that is down' => [static function (self $t): void {
            $header = $t->header('good');
            $t->issuer->answer('/.well-known/openid-configuration', [], 503);
            $down = $t->resource()->decide($t->call([$header]));
            self::assertInstanceOf(ZitadelRefuse::class, $down);
            self::assertSame(503, $down->status);
        }];
    }

    /** @param list<non-empty-string> $listed */
    #[DataProvider('audiences')]
    public function testACustomListOfAudiencesReplacesTheAddress(array $listed, string $audience, int $status): void
    {
        $now = $this->clock->now()->getTimestamp();
        $token = $this->issuer->sign(['aud' => $audience, 'sub' => 'ada', 'auth_time' => $now], $now);
        $resource = $this->auth()->resource(
            new ZitadelResourceUrl(self::API),
            audiences: array_map(static fn(string $a): ZitadelAudience => new ZitadelAudience($a), $listed),
        );
        $result = $resource->decide($this->call(['Bearer ' . $token]));

        self::assertSame($status, $result instanceof ZitadelRefuse ? $result->status : 200);
    }

    /** @return iterable<string, array{list<non-empty-string>, string, int}> */
    public static function audiences(): iterable
    {
        yield 'the address beside a custom list' => [['client'], self::API, 401];
        yield 'a listed audience' => [['client'], 'client', 200];
        yield 'the address without a list' => [[], self::API, 200];
    }

    /** @param array<string, mixed> $changes */
    #[DataProvider('forged')]
    public function testExpiredAndBoundAndForgedTokens(array $changes, string $type, int $status, string $append = '', ?string $header = null): void
    {
        $now = $this->clock->now()->getTimestamp();
        $claims = ['aud' => self::API, 'sub' => 'ada', 'auth_time' => $now, 'jti' => '1', 'exp' => $now + 60];
        if (is_int($changes['exp'] ?? null)) {
            $changes['exp'] = $now + $changes['exp'];
        }
        // A token without an expiry. `sign()` always adds one, so it is removed with null.
        $header ??= array_key_exists('exp', $changes) && $changes['exp'] === null
            ? 'Bearer ' . $this->issuer->sign([...$claims, 'exp' => null], $now)
            : $this->bearer($claims, $changes, $now, $type) . $append;
        $result = $this->resource()->decide($this->call([$header]));

        self::assertSame($status, $result instanceof ZitadelRefuse ? $result->status : 200);
    }

    /** @return iterable<string, array{0: array<string, mixed>, 1: string, 2: int, 3?: string, 4?: string}> */
    public static function forged(): iterable
    {
        yield 'v4 type' => [[], 'JWT', 200];
        yield 'id token' => [['nonce' => 'n'], 'JWT', 401];
        yield 'logout' => [[], 'logout+jwt', 401];
        yield 'expired' => [['exp' => -120], 'at+jwt', 401];
        yield 'bound' => [['cnf' => ['jkt' => 'x']], 'at+jwt', 401];
        yield 'other iss' => [['iss' => 'https://evil'], 'at+jwt', 401];
        yield 'none alg' => [[], 'at+jwt', 401, '', 'Bearer eyJhbGciOiJub25lIn0.eyJzdWIiOiJhZGEifQ.'];
        yield 'bad signer' => [[], 'at+jwt', 401, 'A'];
        yield 'no expiry' => [['exp' => null], 'at+jwt', 401];
    }

    #[DataProvider('documents')]
    public function testDocumentAndConfiguration(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function documents(): iterable
    {
        yield 'the metadata' => [static function (self $t): void {
            $resource = $t->auth()->resource(new ZitadelResourceUrl(self::API . '/v1'), scopes: [new ZitadelScope('orders:read')]);
            self::assertSame(self::API . '/.well-known/oauth-protected-resource/v1', $resource->metadataUrl);
            self::assertSame(
                '{"resource":"https://api.example.com/v1","authorization_servers":["https://issuer.example.com"],"bearer_methods_supported":["header"],"scopes_supported":["orders:read"]}',
                (string) $resource->document()->toResponse($t->factory, $t->factory)->getBody(),
            );
        }];
        foreach (['http://orders.example.com', 'nonsense', self::API . '?a=1'] as $bad) {
            yield 'refuses ' . $bad => [static function (self $t) use ($bad): void {
                $t->expectException(ZitadelConfigInvalidException::class);
                $t->auth()->resource(new ZitadelResourceUrl($bad));
            }];
        }
        yield 'the local verifier' => [static function (self $t): void {
            self::assertInstanceOf(ZitadelLocalVerifier::class, $t->auth()->verifiers->local());
        }];
        yield 'the remote verifier' => [static function (self $t): void {
            self::assertInstanceOf(ZitadelRemoteVerifier::class, $t->auth()->verifiers->remote());
        }];
    }

    /** @param list<string> $order */
    #[DataProvider('checkers')]
    public function testABoundTokenNeedsACheckOfItsKey(array $order): void
    {
        $now = $this->clock->now()->getTimestamp();
        $token = $this->issuer->sign(['aud' => self::API, 'sub' => 'ada', 'auth_time' => $now, 'cnf' => ['jkt' => 'someoneElsesKey']], $now);
        $ignores = new class implements ZitadelProofCheckerInterface {
            public function check(ServerRequestInterface $request, ZitadelClaims $claims): array
            {
                return [];
            }

            public function bindsKey(): bool
            {
                return false;
            }
        };
        $key = openssl_pkey_new(['private_key_type' => OPENSSL_KEYTYPE_EC, 'curve_name' => 'prime256v1']);
        self::assertNotFalse($key);
        openssl_pkey_export($key, $pem);
        self::assertIsString($pem);
        $signature = new ZitadelHttpSignatureChecker(
            [new ZitadelPemSigner(new ZitadelSecret($pem), 'ES256')->publicKey()],
            $this->clock,
            new ZitadelReplayGuard(new ZitadelMemoryCache(clock: $this->clock)),
        );
        $proofs = array_map(static fn(string $name): ZitadelProofCheckerInterface => $name === 'ignores' ? $ignores : $signature, $order);
        $result = $this->auth()->resource(new ZitadelResourceUrl(self::API), proofs: $proofs)->decide($this->call(['Bearer ' . $token]));

        self::assertSame(401, $result instanceof ZitadelRefuse ? $result->status : 200);
    }

    /** @return iterable<string, array{list<string>}> */
    public static function checkers(): iterable
    {
        yield 'ignores the key' => [['ignores']];
        yield 'ignores first' => [['ignores', 'signature']];
        yield 'ignores last' => [['signature', 'ignores']];
    }

    public function testRefusesARoleOfACallerWithoutAnActiveTeam(): void
    {
        $token = $this->issuer->user('ada')->withRole(new ZitadelRole('admin'))->token(self::API);
        $result = $this->resource(roles: ['admin'])->decide($this->call(['Bearer ' . $token->reveal()]));

        self::assertInstanceOf(ZitadelRefuse::class, $result);
        self::assertSame(403, $result->status);
    }

    public function testAnApiNeedsNoClient(): void
    {
        $auth = new ZitadelAuth(new ZitadelAuthConfig($this->issuer->issuer), $this->http(), $this->cache, new ZitadelAuthOptions(clock: $this->clock));
        $token = $this->issuer->user('ada')->token(self::API);

        self::assertInstanceOf(ZitadelProceed::class, $auth->resource(new ZitadelResourceUrl(self::API))->decide($this->call(['Bearer ' . $token->reveal()])));
        $this->expectException(ZitadelConfigInvalidException::class);
        $auth->serviceTokens();
    }

    public function testNeedsEveryRoleOfTheListInTheActiveTeam(): void
    {
        $team = new ZitadelTeamId('acme');
        $both = $this->issuer->user('ada')->inTeam($team)->withRole(new ZitadelRole('admin'))->withRole(new ZitadelRole('reader'))->token(self::API);
        $one = $this->issuer->user('ada')->inTeam($team)->withRole(new ZitadelRole('admin'))->token(self::API);
        $resource = $this->resource(roles: ['admin', 'reader']);

        self::assertInstanceOf(ZitadelProceed::class, $resource->decide($this->call(['Bearer ' . $both->reveal()])));
        $result = $resource->decide($this->call(['Bearer ' . $one->reveal()]));
        self::assertInstanceOf(ZitadelRefuse::class, $result);
        self::assertSame(403, $result->status);
    }

    #[DataProvider('challenges')]
    public function testEveryChallengeNamesTheScopes(string $who): void
    {
        $now = $this->clock->now()->getTimestamp();
        $headers = match ($who) {
            'none' => [],
            'bad' => ['Bearer x.y.z'],
            'elsewhere' => [$this->header('elsewhere')],
            default => ['Bearer ' . $this->issuer->sign(['aud' => self::API, 'sub' => 'ada', 'auth_time' => $now], $now)],
        };
        $result = $this->resource(scopes: ['orders:read'])->decide($this->call($headers));

        self::assertInstanceOf(ZitadelRefuse::class, $result);
        self::assertStringContainsString('scope="orders:read"', (string) $result->challenge?->toHeader());
    }

    /** @return iterable<string, array{string}> */
    public static function challenges(): iterable
    {
        yield 'none' => ['none'];
        yield 'bad' => ['bad'];
        yield 'scope missing' => ['without'];
        yield 'another audience' => ['elsewhere'];
    }

    #[DataProvider('refusedTokens')]
    public function testRefusesATokenWithInvalidToken(string $who): void
    {
        $now = $this->clock->now()->getTimestamp();
        $claims = ['aud' => self::API, 'sub' => 'ada', 'auth_time' => $now, 'jti' => '1', 'exp' => $now + 60];
        $header = match ($who) {
            'another audience' => $this->header('elsewhere'),
            'an expired token' => $this->bearer($claims, ['exp' => $now - 120], $now, 'at+jwt'),
            'an ID token' => $this->bearer($claims, ['nonce' => 'n'], $now, 'JWT'),
            default => $this->bearer($claims, ['cnf' => ['jkt' => 'x']], $now, 'at+jwt'),
        };
        $result = $this->resource()->decide($this->call([$header]));

        self::assertInstanceOf(ZitadelRefuse::class, $result);
        self::assertSame(401, $result->status);
        self::assertStringContainsString('error="invalid_token"', (string) $result->challenge?->toHeader());
    }

    /** @return iterable<string, array{string}> */
    public static function refusedTokens(): iterable
    {
        yield 'another audience' => ['another audience'];
        yield 'an expired token' => ['an expired token'];
        yield 'an ID token' => ['an ID token'];
        yield 'a bound token without a checker' => ['a bound token without a checker'];
    }

    #[DataProvider('malformedAuthorizations')]
    public function testAnswersAMalformedAuthorizationWith400(string $authorization): void
    {
        $result = $this->resource()->decide($this->call([$authorization]));

        self::assertInstanceOf(ZitadelRefuse::class, $result);
        self::assertSame(400, $result->status);
    }

    /** @return iterable<string, array{string}> */
    public static function malformedAuthorizations(): iterable
    {
        yield 'two bearers' => ['Bearer a, Bearer b'];
        yield 'a token with a space' => ['Bearer a b'];
        yield 'a DPoP scheme without a token' => ['DPoP'];
    }

    public function testTakesAnotherSchemeForNoToken(): void
    {
        $result = $this->resource()->decide($this->call(['Basic abc']));

        self::assertInstanceOf(ZitadelRefuse::class, $result);
        self::assertSame(401, $result->status);
        self::assertStringNotContainsString('error', (string) $result->challenge?->toHeader());
    }

    public function testAV4JwtWithoutAuthTimeIsTakenFromAService(): void
    {
        $now = $this->clock->now()->getTimestamp();
        $token = $this->bearer(['aud' => self::API, 'sub' => 'job', 'jti' => '1', 'exp' => $now + 60], ['sid' => null, 'auth_time' => null], $now, 'JWT');
        $resource = $this->auth()->resource(new ZitadelResourceUrl(self::API), callers: [ZitadelPrincipalKind::User, ZitadelPrincipalKind::Service]);

        self::assertInstanceOf(ZitadelProceed::class, $resource->decide($this->call([$token])));
    }

    public function testDoesNotTakeAV4JwtWithoutALoginTraceForAUser(): void
    {
        $now = $this->clock->now()->getTimestamp();
        $token = $this->bearer(['aud' => self::API, 'sub' => 'ada', 'jti' => '1', 'exp' => $now + 60], ['sid' => null, 'auth_time' => null], $now, 'JWT');
        $result = $this->resource()->decide($this->call([$token]));

        self::assertInstanceOf(ZitadelRefuse::class, $result);
        self::assertSame(403, $result->status);
    }

    private function header(string $who): string
    {
        $user = $this->issuer->user('ada')
            ->inTeam(new ZitadelTeamId('acme'))
            ->withRole(new ZitadelRole('reader'))
            ->withScope(new ZitadelScope('orders:read'));

        return 'Bearer ' . match ($who) {
            'good' => $user->token(self::API)->reveal(),
            'elsewhere' => $user->token('https://other')->reveal(),
            'job' => $this->issuer->user('job')->asService()->token(self::API)->reveal(),
            default => 'abc',
        };
    }

    /** @param list<string> $who */
    private function decides(string $kind, array $who, int $status, string $says): void
    {
        $resource = match ($kind) {
            'scoped' => $this->resource(scopes: ['orders:read'], roles: ['reader']),
            'write' => $this->resource(scopes: ['orders:write']),
            'admin' => $this->resource(roles: ['admin']),
            default => $this->resource(),
        };
        // The fake issuer answers 404 to introspection unless an answer is set.
        $this->issuer->answer('/introspect', ['active' => false]);
        $result = $resource->decide($this->call(array_map($this->header(...), $who)));

        self::assertSame($status, $result instanceof ZitadelRefuse ? $result->status : 200);
        if ($result instanceof ZitadelRefuse) {
            self::assertStringContainsString($says, (string) $result->challenge?->toHeader());
            self::assertStringContainsString('resource_metadata=', (string) $result->challenge?->toHeader());
        } else {
            self::assertSame('ada', $result->principal?->id->value);
        }
    }

    /**
     * A token of these claims, where a change to null removes a claim.
     *
     * @param array<string, mixed> $claims
     * @param array<array-key, mixed> $changes
     */
    private function bearer(array $claims, array $changes, int $now, string $type): string
    {
        foreach ($changes as $name => $value) {
            $claims[(string) $name] = $value;
        }

        return 'Bearer ' . $this->issuer->sign(array_filter($claims, static fn(mixed $v): bool => $v !== null), $now, $type);
    }

    /**
     * @param list<non-empty-string> $scopes
     * @param list<non-empty-string> $roles
     */
    private function resource(array $scopes = [], array $roles = []): ZitadelProtectedResource
    {
        return $this->auth()->resource(
            new ZitadelResourceUrl(self::API),
            scopes: array_map(static fn(string $s): ZitadelScope => new ZitadelScope($s), $scopes),
            roles: array_map(static fn(string $r): ZitadelRole => new ZitadelRole($r), $roles),
        );
    }

    /** @param list<string> $headers */
    private function call(array $headers): ServerRequest
    {
        $request = new ServerRequest('GET', self::API . '/');

        return $headers === [] ? $request : $request->withHeader('Authorization', $headers);
    }

    public function testDPoP(): void
    {
        $sender = $this->sender();
        $bound = $this->boundToken($sender);
        $unbound = $this->issuer->user('ada')->token(self::API)->reveal();
        $strict = [$this->checker()];
        $mixed = [$this->checker(allowBearer: true)];
        $url = self::API . '/orders';
        $cases = [
            'a proven token' => ['DPoP', $bound, $url, $strict, 200, []],
            'the htu of the Host header' => ['DPoP', $bound, 'https://evil.example.com/orders', $strict, 401, ['DPoP error="invalid_dpop_proof"']],
            'no proof' => ['DPoP', $bound, '', $strict, 401, ['DPoP error="invalid_dpop_proof"']],
            'no token' => ['', '', '', $strict, 401, ['DPoP resource_metadata=', 'algs="RS256 PS256 ES256 ES384 EdDSA"']],
            'a stolen token as bearer' => ['Bearer', $bound, '', $strict, 401, ['DPoP error="invalid_token"']],
            'a stolen token, bearer allowed' => ['Bearer', $bound, '', $mixed, 401, ['Bearer error="invalid_token"']],
            'a bound bearer token with proof' => ['Bearer', $bound, $url, $mixed, 401, ['Bearer error="invalid_token"']],
            'an unbound token' => ['Bearer', $unbound, '', $strict, 401, ['DPoP error="invalid_token"']],
            'an unbound token, bearer allowed' => ['Bearer', $unbound, '', $mixed, 200, []],
            'an unbound token as DPoP' => ['DPoP', $unbound, $url, $mixed, 401, ['DPoP error="invalid_token"', 'Bearer resource_metadata']],
            'no token, bearer allowed' => ['', '', '', $mixed, 401, ['Bearer resource_metadata', 'DPoP resource_metadata']],
            'DPoP on an API without a checker' => ['DPoP', $bound, $url, [], 401, ['Bearer error="invalid_token"']],
            'an unbound DPoP token, no checker' => ['DPoP', $unbound, $url, [], 401, ['Bearer error="invalid_token"']],
        ];
        foreach ($cases as $name => [$scheme, $token, $signedFor, $proofs, $status, $says]) {
            $response = $this->answer($this->api($proofs), $this->incoming($sender, $scheme, $token, $signedFor));
            $challenges = implode("\n", $response->getHeader('WWW-Authenticate'));

            self::assertSame($status, $response->getStatusCode(), $name . ': ' . $challenges);
            foreach ($says as $part) {
                self::assertStringContainsString($part, $challenges, $name);
            }
        }
        $response = $this->answer(
            $this->api($strict, [new ZitadelScope('x')]),
            $this->incoming($sender, 'DPoP', $bound, $url),
        );
        self::assertSame(403, $response->getStatusCode());
        self::assertStringContainsString('DPoP error="insufficient_scope", scope="x"', $response->getHeaderLine('WWW-Authenticate'));
    }

    public function testAsksForANonceTakesItAndSendsTheNextOne(): void
    {
        $sender = $this->sender();
        $bound = $this->boundToken($sender);
        $sealer = new ZitadelSealer([new ZitadelSecret('0123456789abcdef0123456789abcdef')]);
        $api = $this->api([$this->checker(nonce: $sealer)]);
        $send = fn(string $nonce): ResponseInterface => $this->answer(
            $api,
            $this->incoming($sender, 'DPoP', $bound, self::API . '/orders', $nonce),
        );

        $first = $send('');
        $nonce = $first->getHeaderLine('DPoP-Nonce');
        self::assertSame(401, $first->getStatusCode());
        self::assertNotSame('', $nonce);
        self::assertStringContainsString('error="use_dpop_nonce"', $first->getHeaderLine('WWW-Authenticate'));
        self::assertSame(200, $send($nonce)->getStatusCode());
        // An old nonce passes, and the answer carries the next one.
        $this->clock->advance(new \DateInterval('PT3M'));
        $later = $send($nonce);
        self::assertSame(200, $later->getStatusCode());
        self::assertNotSame('', $later->getHeaderLine('DPoP-Nonce'));
    }

    public function testTheDocumentOfADPoPAPI(): void
    {
        $plain = $this->api([])->document()->jsonSerialize();
        self::assertArrayNotHasKey('dpop_signing_alg_values_supported', $plain);
        self::assertArrayNotHasKey('dpop_bound_access_tokens_required', $plain);

        $strict = $this->api([$this->checker()])->document()->jsonSerialize();
        self::assertSame(['RS256', 'PS256', 'ES256', 'ES384', 'EdDSA'], $strict['dpop_signing_alg_values_supported']);
        self::assertTrue($strict['dpop_bound_access_tokens_required']);

        $both = $this->api([$this->checker(allowBearer: true)])->document()->jsonSerialize();
        self::assertArrayHasKey('dpop_signing_alg_values_supported', $both);
        self::assertArrayNotHasKey('dpop_bound_access_tokens_required', $both);
    }

    public function testABodyStaysReadableAfterACheck(): void
    {
        $signer = DpopKeys::es256();
        $signature = new ZitadelHttpSignatureChecker([$signer->publicKey()], $this->clock, new ZitadelReplayGuard($this->cache));
        $sender = new ZitadelHttpSignatureSender($signer, 'agent', $this->clock);
        $token = $this->issuer->user('ada')->token(self::API);
        $request = $sender->prove(new ServerRequest('POST', self::API . '/orders', [], 'order'), $token);
        self::assertInstanceOf(ServerRequestInterface::class, $request);
        $api = $this->api([$signature]);

        self::assertInstanceOf(ZitadelProceed::class, $api->decide($request));
        self::assertSame('order', $request->getBody()->getContents());
    }

    public function testABodyStaysReadableBehindAnInternalAddress(): void
    {
        $signer = DpopKeys::es256();
        $signature = new ZitadelHttpSignatureChecker([$signer->publicKey()], $this->clock, new ZitadelReplayGuard($this->cache));
        $sender = new ZitadelHttpSignatureSender($signer, 'agent', $this->clock);
        $token = $this->issuer->user('ada')->token(self::API);
        $signed = $sender->prove(new ServerRequest('POST', self::API . '/orders', [], 'order'), $token);
        self::assertInstanceOf(ServerRequestInterface::class, $signed);
        $request = $signed->withUri($signed->getUri()->withHost('internal')->withPort(8080))->withHeader('Host', 'internal:8080');

        self::assertInstanceOf(ZitadelProceed::class, $this->api([$signature])->decide($request));
        self::assertSame('order', $request->getBody()->getContents());
    }

    public function testAnswers429ToAUserWithTooManyUnexpiredProofs(): void
    {
        $sender = $this->sender();
        $bound = $this->boundToken($sender);
        $url = self::API . '/orders';
        $api = $this->api([new ZitadelDPoPChecker(new ZitadelReplayGuard($this->cache), $this->clock, maxProofsPerUser: 1)]);
        $this->answer($api, $this->incoming($sender, 'DPoP', $bound, $url));

        $response = $this->answer($api, $this->incoming($sender, 'DPoP', $bound, $url));

        self::assertSame(429, $response->getStatusCode());
        self::assertSame('5', $response->getHeaderLine('Retry-After'));
        self::assertSame('', $response->getHeaderLine('WWW-Authenticate'));
    }

    private function sender(): ZitadelDPoPSender
    {
        return new ZitadelDPoPSender(DpopKeys::es256(), $this->clock);
    }

    private function boundToken(ZitadelDPoPSender $sender): string
    {
        $now = $this->clock->now()->getTimestamp();

        return $this->issuer->sign(['aud' => self::API, 'sub' => 'ada', 'auth_time' => $now, 'cnf' => ['jkt' => $sender->thumbprint]], $now);
    }

    private function checker(bool $allowBearer = false, ?ZitadelSealer $nonce = null): ZitadelDPoPChecker
    {
        return new ZitadelDPoPChecker(new ZitadelReplayGuard($this->cache), $this->clock, nonce: $nonce, allowBearer: $allowBearer);
    }

    /**
     * @param list<ZitadelProofCheckerInterface> $proofs
     * @param list<ZitadelScope> $scopes
     */
    private function api(array $proofs, array $scopes = []): ZitadelProtectedResource
    {
        return $this->auth()->resource(new ZitadelResourceUrl(self::API), scopes: $scopes, proofs: $proofs);
    }

    /** What the server sees: a Host header that the client chose. */
    private function incoming(ZitadelDPoPSender $sender, string $scheme, string $token, string $signedFor, string $nonce = ''): ServerRequestInterface
    {
        $request = new ServerRequest('GET', 'http://evil.example.com/orders');
        if ($signedFor !== '') {
            $proof = $sender->prove(new Request('GET', $signedFor), new ZitadelAccessToken($token), $nonce);
            $request = $request->withHeader('DPoP', $proof->getHeaderLine('DPoP'));
        }

        return $scheme === '' ? $request : $request->withHeader('Authorization', $scheme . ' ' . $token);
    }

    private function answer(ZitadelProtectedResource $api, ServerRequestInterface $request): ResponseInterface
    {
        $handler = self::createStub(RequestHandlerInterface::class);
        $handler->method('handle')->willReturn(new Response(200));

        return new ZitadelGuardMiddleware($api, $this->http())->process($request, $handler);
    }
}
