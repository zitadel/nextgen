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

final class ZitadelLocalVerifierTest extends AuthTestCase
{
    public function testChecksTypeAndAudience(): void
    {
        $verifier = $this->auth()->verifiers->local();
        $now = $this->clock->now()->getTimestamp();
        $want = new ZitadelExpectation($this->issuer->issuer, [new ZitadelAudience('api')]);
        $good = new ZitadelAccessToken($this->issuer->sign(['aud' => 'api', 'sub' => 'u'], $now));
        self::assertSame('u', $verifier->verify($good, $want)->id->value);

        $idToken = new ZitadelAccessToken($this->issuer->sign(['aud' => 'api', 'sub' => 'u'], $now, 'JWT'));
        $this->expectException(ZitadelTokenInvalidException::class);
        $verifier->verify($idToken, $want);
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function shared(): iterable
    {
        return Vectors::cases('jwt');
    }

    /** @param array<string, mixed> $case */
    #[DataProvider('shared')]
    public function testJudgesTheSharedVectors(array $case): void
    {
        $file = Vectors::file('jwt');
        $issuer = new ZitadelIssuer(Vectors::text($file['issuer']));
        $clock = new ZitadelFixedClock(new \DateTimeImmutable('@' . Vectors::number($file['now'])));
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
        $error = null;
        try {
            $verifier->verify(
                new ZitadelAccessToken(Vectors::text($case['token'])),
                new ZitadelExpectation($issuer, [new ZitadelAudience(Vectors::text($file['audience']))]),
            );
        } catch (ZitadelAuthException $e) {
            $error = $e->errorCode->value;
        }

        self::assertSame($case['error'], $error);
    }
}
