<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Resource;

use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\Attributes\DataProvider;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Guard\ZitadelProceed;
use Zitadel\Auth\Guard\ZitadelRefuse;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Jose\ZitadelPemSigner;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Proof\ZitadelHttpSignatureChecker;
use Zitadel\Auth\Proof\ZitadelProofCheckerInterface;
use Zitadel\Auth\Proof\ZitadelReplayGuard;
use Zitadel\Auth\Resource\ZitadelLocalVerifier;
use Zitadel\Auth\Resource\ZitadelProtectedResource;
use Zitadel\Auth\Resource\ZitadelRemoteVerifier;
use Zitadel\Auth\Testkit\ZitadelFakeIssuer;
use Zitadel\Auth\Tests\AuthTestCase;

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

    public function testARoleNeedsAnActiveTeam(): void
    {
        $token = $this->issuer->user('ada')->withRole(new ZitadelRole('admin'))->token(self::API);
        $result = $this->resource(roles: ['admin'])->decide($this->call(['Bearer ' . $token->reveal()]));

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
}
