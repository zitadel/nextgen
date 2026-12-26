<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Jose;

use PHPUnit\Framework\Attributes\DataProvider;
use Zitadel\Auth\Failure\ZitadelTokenExpiredException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Jose\ZitadelJwt;
use Zitadel\Auth\Jose\ZitadelStandardAlgorithms;
use Zitadel\Auth\Tests\AuthTestCase;

final class ZitadelJwtTest extends AuthTestCase
{
    private const int NOW = 1_800_000_000;

    public function testAcceptsAGoodToken(): void
    {
        $jwt = ZitadelJwt::parse($this->issuer->sign(['aud' => ['api'], 'sub' => 'u'], self::NOW));
        $jwt->verify($this->issuer->signer->publicKey(), ZitadelStandardAlgorithms::all());
        $jwt->validate($this->issuer->issuer, [new ZitadelAudience('api')], self::NOW, 'at+jwt');

        self::assertSame('u', $jwt->claims->string('sub'));
        self::assertSame('fake-1', $jwt->keyId()?->value);
    }

    /** @param array<string, mixed> $claims */
    #[DataProvider('refused')]
    public function testRefusesABadClaim(array $claims, string $exception): void
    {
        $jwt = ZitadelJwt::parse($this->issuer->sign(['aud' => 'api', ...$claims], self::NOW));
        $this->expectException($exception === 'expired' ? ZitadelTokenExpiredException::class : ZitadelTokenInvalidException::class);

        $jwt->validate($this->issuer->issuer, [new ZitadelAudience('api')], self::NOW, 'at+jwt');
    }

    /** @return iterable<string, array{array<string, mixed>, string}> */
    public static function refused(): iterable
    {
        yield 'issuer' => [['iss' => 'https://evil.example.com'], 'invalid'];
        yield 'audience' => [['aud' => 'other'], 'invalid'];
        yield 'expired' => [['exp' => self::NOW - 61], 'expired'];
        yield 'no expiry' => [['exp' => null], 'invalid'];
        yield 'future' => [['nbf' => self::NOW + 600], 'invalid'];
    }

    public function testRefusesAChangedTokenAndTheNoneAlgorithm(): void
    {
        [$header, , $signature] = explode('.', $this->issuer->sign(['sub' => 'u'], self::NOW));
        $changed = $header . '.' . rtrim(base64_encode('{"sub":"admin"}'), '=') . '.' . $signature;
        $none = rtrim(base64_encode('{"alg":"none"}'), '=') . '.' . rtrim(base64_encode('{"sub":"u"}'), '=') . '.';
        foreach ([$changed, $none] as $token) {
            try {
                ZitadelJwt::parse($token)->verify($this->issuer->signer->publicKey(), ZitadelStandardAlgorithms::all());
                self::fail('The token was accepted.');
            } catch (ZitadelTokenInvalidException $e) {
                self::assertStringNotContainsString($token, $e->getMessage());
            }
        }
    }

    public function testRefusesTextThatIsNotAJwt(): void
    {
        $this->expectException(ZitadelTokenInvalidException::class);

        ZitadelJwt::parse('opaque');
    }
}
