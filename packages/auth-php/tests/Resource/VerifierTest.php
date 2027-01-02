<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Resource;

use PHPUnit\Framework\Attributes\DataProvider;
use Psr\Http\Message\RequestInterface;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Dialect\ZitadelExpectation;
use Zitadel\Auth\Dialect\ZitadelV4Dialect;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Internal\Base64Url;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Jose\ZitadelKeySet;
use Zitadel\Auth\Jose\ZitadelPublicKey;
use Zitadel\Auth\Jose\ZitadelStandardAlgorithms;
use Zitadel\Auth\Metadata\ZitadelDiscovery;
use Zitadel\Auth\Resource\ZitadelLocalVerifier;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Tests\AuthTestCase;
use Zitadel\Auth\Tests\TestKeys;

final class VerifierTest extends AuthTestCase
{
    /** @return array{audience: string, issuer: string, now: int, jwks: array{keys: list<array<string, string>>}, cases: list<array{name: string, token: string, error: string|null}>} */
    private static function jwt(): array
    {
        return [
            'audience' => 'https://api.example.com',
            'cases' => [
                [
                    'name' => 'RS256',
                    'token' => TestKeys::jws('rsa-1', '{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}', '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}'),
                    'error' => null,
                ],
                [
                    'name' => 'ES256',
                    'token' => TestKeys::jws('ec-1', '{"alg":"ES256","kid":"ec-1","typ":"at+jwt"}', '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}'),
                    'error' => null,
                ],
                [
                    'name' => 'v4 type JWT',
                    'token' => TestKeys::jws('rsa-1', '{"alg":"RS256","kid":"rsa-1","typ":"JWT"}', '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}'),
                    'error' => null,
                ],
                [
                    'name' => 'expired',
                    'token' => TestKeys::jws('rsa-1', '{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}', '{"aud":["https://api.example.com"],"client_id":"app","exp":1799996400,"iat":1799992800,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}'),
                    'error' => 'token_expired',
                ],
                [
                    'name' => 'not yet valid',
                    'token' => TestKeys::jws('rsa-1', '{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}', '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","nbf":1800003600,"sub":"ada"}'),
                    'error' => 'token_invalid',
                ],
                [
                    'name' => 'changed claims',
                    'token' => TestKeys::reclaimed(TestKeys::jws('rsa-1', '{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}', '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}'), '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"eve"}'),
                    'error' => 'token_invalid',
                ],
                [
                    'name' => 'wrong key',
                    'token' => TestKeys::jws('other-rsa', '{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}', '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}'),
                    'error' => 'token_invalid',
                ],
                [
                    'name' => 'wrong issuer',
                    'token' => TestKeys::jws('rsa-1', '{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}', '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://evil.example.com","jti":"j1","sub":"ada"}'),
                    'error' => 'token_invalid',
                ],
                [
                    'name' => 'expired and wrong audience',
                    'token' => TestKeys::jws('ec-strict', '{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}', '{"aud":["https://other.example.com"],"client_id":"app","exp":1799996400,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}'),
                    'error' => 'token_expired',
                ],
                [
                    'name' => 'wrong audience',
                    'token' => TestKeys::jws('rsa-1', '{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}', '{"aud":"https://other.example.com","client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}'),
                    'error' => 'token_invalid',
                ],
                [
                    'name' => 'ID token',
                    'token' => TestKeys::jws('rsa-1', '{"alg":"RS256","kid":"rsa-1","typ":"JWT"}', '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","nonce":"n","sub":"ada"}'),
                    'error' => 'token_invalid',
                ],
                [
                    'name' => 'logout token',
                    'token' => TestKeys::jws('rsa-1', '{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}', '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}'),
                    'error' => 'token_invalid',
                ],
                [
                    'name' => 'no algorithm',
                    'token' => TestKeys::unsigned('{"alg":"none","typ":"at+jwt"}', '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}'),
                    'error' => 'token_invalid',
                ],
                [
                    'name' => 'public key as HMAC secret',
                    'token' => TestKeys::hmac(self::publicPem('rsa-1'), '{"alg":"HS256","kid":"rsa-1","typ":"at+jwt"}', '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}'),
                    'error' => 'token_invalid',
                ],
                [
                    'name' => 'not a token',
                    'token' => 'abc',
                    'error' => 'token_invalid',
                ],
                [
                    'name' => 'strict baseline',
                    'token' => TestKeys::jws('ec-strict', '{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}', '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}'),
                    'error' => null,
                ],
                [
                    'name' => 'crit that is null',
                    'token' => TestKeys::jws('ec-strict', '{"alg":"ES256","kid":"ec-strict","typ":"at+jwt","crit":null}', '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}'),
                    'error' => 'token_invalid',
                ],
                [
                    'name' => 'alg in upper case',
                    'token' => TestKeys::jws('ec-strict', '{"kid":"ec-strict","typ":"at+jwt","ALG":"ES256"}', '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}'),
                    'error' => 'token_invalid',
                ],
                [
                    'name' => 'padded signature',
                    'token' => TestKeys::jws('ec-strict', '{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}', '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}') . '==',
                    'error' => 'token_invalid',
                ],
                [
                    'name' => 'line break in the signature',
                    'token' => TestKeys::broken(TestKeys::jws('ec-strict', '{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}', '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}')),
                    'error' => 'token_invalid',
                ],
                [
                    'name' => 'unused bits set in the signature',
                    'token' => TestKeys::unusedBits(TestKeys::jws('ec-strict', '{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}', '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}')),
                    'error' => 'token_invalid',
                ],
                [
                    'name' => 'nbf that is a string',
                    'token' => TestKeys::jws('ec-strict', '{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}', '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada","nbf":"1"}'),
                    'error' => 'token_invalid',
                ],
                [
                    'name' => 'iat that is a string',
                    'token' => TestKeys::jws('ec-strict', '{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}', '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":"1","iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}'),
                    'error' => 'token_invalid',
                ],
                [
                    'name' => 'four parts',
                    'token' => TestKeys::jws('ec-strict', '{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}', '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}') . '.AAAA',
                    'error' => 'token_invalid',
                ],
                [
                    'name' => 'nbf that is null',
                    'token' => TestKeys::jws('ec-strict', '{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}', '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada","nbf":null}'),
                    'error' => 'token_invalid',
                ],
                [
                    'name' => 'typ that is a number',
                    'token' => TestKeys::jws('ec-strict', '{"alg":"ES256","kid":"ec-strict","typ":5}', '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}'),
                    'error' => 'token_invalid',
                ],
                [
                    'name' => 'typ that is a list',
                    'token' => TestKeys::jws('ec-strict', '{"alg":"ES256","kid":"ec-strict","typ":["at+jwt"]}', '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}'),
                    'error' => 'token_invalid',
                ],
                [
                    'name' => 'empty kid',
                    'token' => TestKeys::jws('ec-strict', '{"alg":"ES256","kid":"","typ":"at+jwt"}', '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}'),
                    'error' => 'token_invalid',
                ],
                [
                    'name' => 'PS256',
                    'token' => TestKeys::jws('rsa-pss', '{"alg":"PS256","kid":"rsa-pss","typ":"at+jwt"}', '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}'),
                    'error' => null,
                ],
                [
                    'name' => 'exp that is too large',
                    'token' => TestKeys::jws('ec-strict', '{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}', '{"aud":["https://api.example.com"],"client_id":"app","exp":1e+300,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}'),
                    'error' => 'token_invalid',
                ],
                [
                    'name' => 'nbf that is too large',
                    'token' => TestKeys::jws('ec-strict', '{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}', '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada","nbf":10000000000000000000}'),
                    'error' => 'token_invalid',
                ],
                [
                    'name' => 'byte order mark before the claims',
                    'token' => TestKeys::jws('ec-strict', '{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}', "\xEF\xBB\xBF{\"aud\":[\"https://api.example.com\"],\"client_id\":\"app\",\"exp\":1800003600,\"iat\":1800000000,\"iss\":\"https://zitadel.example.com\",\"jti\":\"j1\",\"sub\":\"ada\"}"),
                    'error' => 'token_invalid',
                ],
                [
                    'name' => 'claims that are not UTF-8',
                    'token' => TestKeys::jws('ec-strict', '{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}', "{\"aud\":[\"https://api.example.com\"],\"client_id\":\"app\",\"exp\":1800003600,\"iat\":1800000000,\"iss\":\"https://zitadel.example.com\",\"jti\":\"j1\",\"sub\":\"ada\",\"x\":\"\xFF\"}"),
                    'error' => 'token_invalid',
                ],
            ],
            'issuer' => 'https://zitadel.example.com',
            'jwks' => [
                'keys' => [
                    [
                        'use' => 'sig',
                        'kid' => 'rsa-1',
                        'alg' => 'RS256',
                        ...TestKeys::jwk('rsa-1'),
                    ],
                    [
                        'use' => 'sig',
                        'kid' => 'ec-1',
                        'alg' => 'ES256',
                        ...TestKeys::jwk('ec-1'),
                    ],
                    [
                        'kid' => 'ec-strict',
                        'alg' => 'ES256',
                        'use' => 'sig',
                        ...TestKeys::jwk('ec-strict'),
                    ],
                    [
                        'kid' => 'rsa-pss',
                        'alg' => 'PS256',
                        'use' => 'sig',
                        ...TestKeys::jwk('rsa-pss'),
                    ],
                ],
            ],
            'now' => 1800000000,
        ];
    }

    /** @param array<string, mixed> $answer */
    #[DataProvider('refusesAnInactiveTokenCases')]
    public function testRefusesAnInactiveToken(array $answer): void
    {
        $this->issuer->answer('/introspect', $answer);
        $this->expectException(ZitadelTokenInvalidException::class);
        $this->auth()->verifiers->remote()->verify(new ZitadelAccessToken('t'), $this->want());
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function refusesAnInactiveTokenCases(): iterable
    {
        yield 'refuses an inactive token' => [['active' => false]];
        yield 'refuses a token of another API' => [['active' => true, 'aud' => 'other', 'sub' => 'u']];
    }

    #[DataProvider('keepsAPositiveAnswerForTheGivenTimeCases')]
    public function testKeepsAPositiveAnswerForTheGivenTime(?string $time, int $calls): void
    {
        $this->issuer->answer('/introspect', ['active' => true, 'aud' => 'api', 'sub' => 'u', 'iss' => $this->issuer->issuer->value, 'exp' => $this->clock->now()->getTimestamp() + 60]);
        $verifier = $this->auth()->verifiers->remote($time === null ? null : new \DateInterval($time));
        $verifier->verify(new ZitadelAccessToken('first'), $this->want());
        $sent = count($this->issuer->requests);
        $verifier->verify(new ZitadelAccessToken('opaque'), $this->want());
        $verifier->verify(new ZitadelAccessToken('opaque'), $this->want());
        self::assertCount($sent + $calls, $this->issuer->requests);
    }

    /** @return iterable<string, array{?string, int}> */
    public static function keepsAPositiveAnswerForTheGivenTimeCases(): iterable
    {
        yield 'asks every time' => [null, 2];
        yield 'keeps the answer for the cache time' => ['PT30S', 1];
    }

    /** @param array<string, mixed> $changes */
    #[DataProvider('refusesATokenCases')]
    public function testRefusesAToken(array $changes, ?int $start = null): void
    {
        $this->refusesTheIncompleteAnswer($changes, $start);
    }

    /** @return iterable<string, array{array<string, mixed>, 1?: int|null}> */
    public static function refusesATokenCases(): iterable
    {
        yield 'refuses a token without exp' => [['exp' => null]];
        yield 'refuses a token that is not valid yet' => [[], 3600];
    }

    public function testRefusesATokenWithoutAnIssuer(): void
    {
        $this->refusesTheIncompleteAnswer(['iss' => null]);
    }

    public function testRefusesARefreshTokenThatIntrospectionCallsActive(): void
    {
        $this->refusesTheIncompleteAnswer(['token_type' => 'refresh_token']);
    }

    public function testRefusesAnOpaqueTokenWhenAResourceRequiresAType(): void
    {
        $now = $this->clock->now()->getTimestamp();
        $this->issuer->answer('/introspect', ['active' => true, 'aud' => 'api', 'sub' => 'u', 'iss' => $this->issuer->issuer->value, 'exp' => $now + 300]);
        $want = new ZitadelExpectation($this->issuer->issuer, [new ZitadelAudience('api')], 'at+jwt');
        $this->expectException(ZitadelTokenInvalidException::class);

        $this->auth()->verifiers->remote()->verify(new ZitadelAccessToken('t'), $want);
    }

    public function testAcceptsAnAnswerThatNamesTheRequiredType(): void
    {
        $now = $this->clock->now()->getTimestamp();
        $this->issuer->answer('/introspect', ['active' => true, 'aud' => 'api', 'sub' => 'u', 'iss' => $this->issuer->issuer->value, 'exp' => $now + 300, 'typ' => 'at+jwt']);
        $want = new ZitadelExpectation($this->issuer->issuer, [new ZitadelAudience('api')], 'at+jwt');

        self::assertSame('u', $this->auth()->verifiers->remote()->verify(new ZitadelAccessToken('t'), $want)->id->value);
    }

    /** @param array<string, mixed> $changes */
    #[DataProvider('incomplete')]
    public function testIntrospectionNeedsExpiryIssuerAndStart(array $changes, ?int $start = null, bool $accepted = false): void
    {
        if (!$accepted) {
            $this->refusesTheIncompleteAnswer($changes, $start);

            return;
        }
        $now = $this->clock->now()->getTimestamp();
        $answer = ['active' => true, 'aud' => 'api', 'sub' => 'u', 'iss' => $this->issuer->issuer->value, 'exp' => $now + 300];
        $this->issuer->answer('/introspect', array_filter([...$answer, ...$changes], static fn(mixed $v): bool => $v !== null));

        self::assertSame('u', $this->auth()->verifiers->remote()->verify(new ZitadelAccessToken('t'), $this->want())->id->value);
    }

    /** @param array<string, mixed> $changes */
    private function refusesTheIncompleteAnswer(array $changes, ?int $start = null): void
    {
        $now = $this->clock->now()->getTimestamp();
        $answer = ['active' => true, 'aud' => 'api', 'sub' => 'u', 'iss' => $this->issuer->issuer->value, 'exp' => $now + 300];
        if ($start !== null) {
            $answer['nbf'] = $now + $start;
        }
        $this->issuer->answer('/introspect', array_filter([...$answer, ...$changes], static fn(mixed $v): bool => $v !== null));
        $this->expectException(ZitadelTokenInvalidException::class);

        $this->auth()->verifiers->remote()->verify(new ZitadelAccessToken('t'), $this->want());
    }

    /** @return iterable<string, array{0: array<string, mixed>, 1?: int|null, 2?: bool}> */
    public static function incomplete(): iterable
    {
        yield 'a complete answer' => [[], null, true];
        yield 'text expiry' => [['exp' => 'never']];
        yield 'other issuer' => [['iss' => 'https://evil.test']];
    }

    #[DataProvider('jwtVectors')]
    public function testJWTVectors(mixed $case): void
    {
        $case = Json::map($case) ?? [];
        if (isset($case['type'])) {
            $type = $case['type'];
            assert(is_string($type));
            $token = $this->issuer->sign(['aud' => 'api', 'sub' => 'u'], $this->clock->now()->getTimestamp(), $type);
            $verifier = $this->auth()->verifiers->local();
            $want = $this->want();
        } else {
            $token = $case['token'];
            assert(is_string($token));
            $issuer = new ZitadelIssuer(self::jwt()['issuer']);
            $clock = new ZitadelFixedClock(self::jwt()['now']);
            $http = $this->http();
            $keys = new ZitadelKeySet(
                new ZitadelDiscovery($issuer, $http, $this->cache, clock: $this->clock),
                $http,
                $this->cache,
                [],
                array_values(array_map(
                    static fn(mixed $k): ZitadelPublicKey => ZitadelPublicKey::fromJwk(Json::map($k) ?? []),
                    (array) (Json::map(self::jwt()['jwks'])['keys'] ?? []),
                )),
            );
            $verifier = new ZitadelLocalVerifier($keys, new ZitadelV4Dialect(), $clock, ZitadelStandardAlgorithms::all());
            $want = new ZitadelExpectation($issuer, [new ZitadelAudience(self::jwt()['audience'])]);
        }
        $error = null;
        try {
            $verifier->verify(new ZitadelAccessToken($token), $want);
        } catch (ZitadelAuthException $e) {
            $error = $e->errorCode->value;
        }

        self::assertSame($case['error'], $error);
    }

    /** @return iterable<string, array{mixed}> */
    public static function jwtVectors(): iterable
    {
        foreach (self::jwt()['cases'] as $case) {
            yield $case['name'] => [$case];
        }
        // An ID token is no access token, by its type.
        yield 'an access token' => [['type' => 'at+jwt', 'error' => null]];
        yield 'an ID token by its type' => [['type' => 'JWT', 'error' => 'token_invalid']];
    }

    public function testATokenIdThatIsAnEmptyStringIsAccepted(): void
    {
        $token = $this->issuer->sign(['aud' => 'api', 'sub' => 'u', 'jti' => ''], $this->clock->now()->getTimestamp(), 'JWT');

        $principal = $this->auth()->verifiers->local()->verify(new ZitadelAccessToken($token), $this->want());

        self::assertSame('u', $principal->id->value);
    }

    public function testANullNonceStillMarksAnIdToken(): void
    {
        $token = $this->issuer->sign(['aud' => 'api', 'sub' => 'u', 'jti' => 'j', 'nonce' => null], $this->clock->now()->getTimestamp(), 'JWT');
        $this->expectException(ZitadelTokenInvalidException::class);

        $this->auth()->verifiers->local()->verify(new ZitadelAccessToken($token), $this->want());
    }

    public function testARequiredTypeRefusesTheTypeJwt(): void
    {
        $token = $this->issuer->sign(['aud' => 'api', 'sub' => 'u', 'jti' => 'j'], $this->clock->now()->getTimestamp(), 'JWT');
        $want = new ZitadelExpectation($this->issuer->issuer, [new ZitadelAudience('api')], 'at+jwt');
        $this->expectException(ZitadelTokenInvalidException::class);

        $this->auth()->verifiers->local()->verify(new ZitadelAccessToken($token), $want);
    }

    public function testATokenOfAnUnacceptedAlgorithmAsksForNoKey(): void
    {
        $token = Base64Url::encode('{"alg":"HS256","typ":"at+jwt"}') . '.' . Base64Url::encode('{}') . '.';
        try {
            $this->auth()->verifiers->local()->verify(new ZitadelAccessToken($token), $this->want());
            self::fail('The token was accepted.');
        } catch (ZitadelTokenInvalidException) {
            self::assertSame([], array_filter($this->issuer->requests, static fn(RequestInterface $r): bool => $r->getUri()->getPath() === '/keys'));
        }
    }

    private function want(): ZitadelExpectation
    {
        return new ZitadelExpectation($this->issuer->issuer, [new ZitadelAudience('api')]);
    }

    private static function publicPem(string $name): string
    {
        $key = openssl_pkey_get_private(TestKeys::pem($name));
        self::assertNotFalse($key);
        $details = openssl_pkey_get_details($key);
        self::assertIsArray($details);
        self::assertIsString($details['key']);

        return $details['key'];
    }
}
