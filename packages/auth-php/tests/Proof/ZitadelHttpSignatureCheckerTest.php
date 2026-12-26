<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Proof;

use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelProofInvalidException;
use Zitadel\Auth\Failure\ZitadelProofRepeatedException;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Jose\ZitadelPemSigner;
use Zitadel\Auth\Jose\ZitadelPublicKey;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Proof\ZitadelHttpSignatureChecker;
use Zitadel\Auth\Proof\ZitadelHttpSignatureSender;
use Zitadel\Auth\Proof\ZitadelReplayGuard;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Tests\Vectors;

final class ZitadelHttpSignatureCheckerTest extends TestCase
{
    public function testAcceptsASignedRequestOnceAndNothingChanged(): void
    {
        $key = openssl_pkey_new(['private_key_type' => OPENSSL_KEYTYPE_EC, 'curve_name' => 'prime256v1']);
        self::assertNotFalse($key);
        openssl_pkey_export($key, $pem);
        self::assertIsString($pem);
        $clock = new ZitadelFixedClock();
        $signer = new ZitadelPemSigner(new ZitadelSecret($pem), 'ES256');
        $request = new ZitadelHttpSignatureSender($signer, '', $clock)
            ->prove(new ServerRequest('POST', 'https://api.test/a', [], 'data'), new ZitadelAccessToken('t'));
        self::assertInstanceOf(ServerRequest::class, $request);
        $checker = new ZitadelHttpSignatureChecker(
            [$signer->publicKey()],
            $clock,
            replayGuard: new ZitadelReplayGuard(new ZitadelMemoryCache(clock: $clock)),
        );
        $claims = new ZitadelClaims([]);

        foreach ([
            $request->withHeader('Authorization', 'Bearer other'),
            $request->withUri($request->getUri()->withPath('/b')),
            $request->withBody(\Nyholm\Psr7\Stream::create('else')),
            $request->withoutHeader('Signature'),
        ] as $changed) {
            try {
                $checker->check($changed, $claims);
                self::fail('A changed request was accepted.');
            } catch (ZitadelProofInvalidException) {
            }
        }
        self::assertSame([], $checker->check($request, $claims));
        $this->expectException(ZitadelProofRepeatedException::class);
        $checker->check($request, $claims);
    }

    public function testRefusesAnOldSignature(): void
    {
        $key = openssl_pkey_new(['private_key_type' => OPENSSL_KEYTYPE_EC, 'curve_name' => 'prime256v1']);
        self::assertNotFalse($key);
        openssl_pkey_export($key, $pem);
        self::assertIsString($pem);
        $clock = new ZitadelFixedClock();
        $signer = new ZitadelPemSigner(new ZitadelSecret($pem), 'ES256');
        $request = new ZitadelHttpSignatureSender($signer, '', $clock)->prove(new ServerRequest('GET', 'https://api.test/'), null);
        self::assertInstanceOf(ServerRequest::class, $request);
        $clock->advance(61);
        $this->expectException(ZitadelProofInvalidException::class);

        new ZitadelHttpSignatureChecker([$signer->publicKey()], $clock)->check($request, new ZitadelClaims([]));
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function shared(): iterable
    {
        return Vectors::cases('http_signature');
    }

    /** @param array<string, mixed> $case */
    #[DataProvider('shared')]
    public function testJudgesTheSharedVectors(array $case): void
    {
        $file = Vectors::file('http_signature');
        $keys = array_values(array_map(
            static fn(mixed $k): ZitadelPublicKey => ZitadelPublicKey::fromJwk(Json::map($k) ?? []),
            (array) (Json::map($file['jwks'])['keys'] ?? []),
        ));
        $checker = new ZitadelHttpSignatureChecker($keys, new ZitadelFixedClock(new \DateTimeImmutable('@' . Vectors::number($file['now']))), new \DateInterval('PT' . Vectors::number($file['maxAgeSeconds']) . 'S'));
        $request = new ServerRequest(Vectors::text($case['method']), Vectors::text($case['url']), array_map(Vectors::text(...), Json::map($case['headers']) ?? []), Vectors::text($case['body'] ?? ''));
        $valid = true;
        try {
            $checker->check($request, new ZitadelClaims([]));
        } catch (ZitadelProofInvalidException) {
            $valid = false;
        }

        self::assertSame($case['valid'], $valid);
    }
}
