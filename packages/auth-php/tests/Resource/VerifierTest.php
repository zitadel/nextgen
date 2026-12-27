<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Resource;

use PHPUnit\Framework\Attributes\DataProvider;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Dialect\ZitadelExpectation;
use Zitadel\Auth\Dialect\ZitadelV4Dialect;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Jose\ZitadelKeySet;
use Zitadel\Auth\Jose\ZitadelPublicKey;
use Zitadel\Auth\Jose\ZitadelStandardAlgorithms;
use Zitadel\Auth\Metadata\ZitadelDiscovery;
use Zitadel\Auth\Resource\ZitadelLocalVerifier;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Tests\AuthTestCase;
use Zitadel\Auth\Tests\Vectors;

final class VerifierTest extends AuthTestCase
{
    #[DataProvider('introspections')]
    public function testIntrospectionRefusesInactive(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function introspections(): iterable
    {
        foreach (['inactive' => ['active' => false], 'foreign' => ['active' => true, 'aud' => 'other', 'sub' => 'u']] as $name => $answer) {
            yield $name => [static function (self $t) use ($answer): void {
                $t->issuer->answer('/introspect', $answer);
                $t->expectException(ZitadelTokenInvalidException::class);
                $t->auth()->verifiers->remote()->verify(new ZitadelAccessToken('t'), $t->want());
            }];
        }
        // By default every check asks again; a cache time keeps the answer.
        foreach (['asks every time' => [null, 2], 'keeps the answer for the cache time' => ['PT30S', 1]] as $name => [$time, $calls]) {
            yield $name => [static function (self $t) use ($time, $calls): void {
                $t->issuer->answer('/introspect', ['active' => true, 'aud' => 'api', 'sub' => 'u', 'iss' => $t->issuer->issuer->value, 'exp' => $t->clock->now()->getTimestamp() + 60]);
                $auth = $t->auth();
                $verifier = $auth->verifiers->remote($time === null ? null : new \DateInterval($time));
                $verifier->verify(new ZitadelAccessToken('first'), $t->want());
                $sent = count($t->issuer->requests);
                $verifier->verify(new ZitadelAccessToken('opaque'), $t->want());
                $verifier->verify(new ZitadelAccessToken('opaque'), $t->want());
                self::assertCount($sent + $calls, $t->issuer->requests);
            }];
        }
    }

    #[DataProvider('jwtVectors')]
    public function testJWTVectors(mixed $case): void
    {
        $case = Json::map($case) ?? [];
        if (isset($case['type'])) {
            $token = $this->issuer->sign(['aud' => 'api', 'sub' => 'u'], $this->clock->now()->getTimestamp(), Vectors::text($case['type']));
            $verifier = $this->auth()->verifiers->local();
            $want = $this->want();
        } else {
            $token = Vectors::text($case['token']);
            $file = Vectors::file('jwt');
            $issuer = new ZitadelIssuer(Vectors::text($file['issuer']));
            $clock = new ZitadelFixedClock(Vectors::number($file['now']));
            $http = $this->http();
            $keys = new ZitadelKeySet(
                new ZitadelDiscovery($issuer, $http, $this->cache),
                $http,
                $this->cache,
                [],
                array_values(array_map(
                    static fn(mixed $k): ZitadelPublicKey => ZitadelPublicKey::fromJwk(Json::map($k) ?? []),
                    (array) (Json::map($file['jwks'])['keys'] ?? []),
                )),
            );
            $verifier = new ZitadelLocalVerifier($keys, new ZitadelV4Dialect(), $clock, ZitadelStandardAlgorithms::all());
            $want = new ZitadelExpectation($issuer, [new ZitadelAudience(Vectors::text($file['audience']))]);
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
        foreach (Vectors::cases('jwt') as $name => [$case]) {
            yield $name => [$case];
        }
        // An ID token is no access token, by its type.
        yield 'an access token' => [['type' => 'at+jwt', 'error' => null]];
        yield 'an ID token by its type' => [['type' => 'JWT', 'error' => 'token_invalid']];
    }

    /** @param array<string, mixed> $changes */
    #[DataProvider('incomplete')]
    public function testIntrospectionNeedsExpiryIssuerAndStart(array $changes, ?int $start = null, bool $accepted = false): void
    {
        $now = $this->clock->now()->getTimestamp();
        $answer = ['active' => true, 'aud' => 'api', 'sub' => 'u', 'iss' => $this->issuer->issuer->value, 'exp' => $now + 300];
        if ($start !== null) {
            $answer['nbf'] = $now + $start;
        }
        $this->issuer->answer('/introspect', array_filter([...$answer, ...$changes], static fn(mixed $v): bool => $v !== null));
        if (!$accepted) {
            $this->expectException(ZitadelTokenInvalidException::class);
        }

        self::assertSame('u', $this->auth()->verifiers->remote()->verify(new ZitadelAccessToken('t'), $this->want())->id->value);
    }

    /** @return iterable<string, array{0: array<string, mixed>, 1?: int|null, 2?: bool}> */
    public static function incomplete(): iterable
    {
        yield 'a complete answer' => [[], null, true];
        yield 'no expiry' => [['exp' => null]];
        yield 'text expiry' => [['exp' => 'never']];
        yield 'no issuer' => [['iss' => null]];
        yield 'other issuer' => [['iss' => 'https://evil.test']];
        yield 'not yet' => [[], 3600];
        yield 'refresh' => [['token_type' => 'refresh_token']];
    }

    private function want(): ZitadelExpectation
    {
        return new ZitadelExpectation($this->issuer->issuer, [new ZitadelAudience('api')]);
    }
}
