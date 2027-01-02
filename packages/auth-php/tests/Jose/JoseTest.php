<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Jose;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\Attributes\TestWith;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelTokenExpiredException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Identifier\ZitadelKeyId;
use Zitadel\Auth\Internal\Base64Url;
use Zitadel\Auth\Internal\Der;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Jose\ZitadelAlgorithmInterface;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Jose\ZitadelJwt;
use Zitadel\Auth\Jose\ZitadelKeyFileSigner;
use Zitadel\Auth\Jose\ZitadelPemDecrypter;
use Zitadel\Auth\Jose\ZitadelPemSigner;
use Zitadel\Auth\Jose\ZitadelPublicKey;
use Zitadel\Auth\Jose\ZitadelStandardAlgorithms;
use Zitadel\Auth\Jose\ZitadelThumbprint;
use Zitadel\Auth\Tests\AuthTestCase;
use Zitadel\Auth\Tests\TestKeys;

final class JoseTest extends AuthTestCase
{
    private const array THUMBPRINT = [
        [
            'jwk' => [
                'kty' => 'RSA',
                'n' => '0vx7agoebGcQSuuPiLJXZptN9nndrQmbXEps2aiAFbWhM78LhWx4cbbfAAtVT86zwu1RK7aPFFxuhDR1L6tSoc_BJECPebWKRXjBZCiFV4n3oknjhMstn64tZ_2W-5JsGY4Hc5n9yBXArwl93lqt7_RN5w6Cf0h4QyQ5v-65YGjQR0_FDW2QvzqY368QQMicAtaSqzs8KJZgnYb9c7d0zgdAZHzu6qMQvRL5hajrn1n91CbOpbISD08qNLyrdkt-bFTWhAI4vMQFh6WeZu0fM4lFd2NcRwr3XPksINHaQ-G_xBniIqbw0Ls1jF44-csFCur-kEgU8awapJzKnqDKgw',
                'e' => 'AQAB',
                'alg' => 'RS256',
                'kid' => '2011-04-29',
            ],
            'thumbprint' => 'NzbLsXh8uDCcd-6MNwXF4W_7noWXFZAfHkxZsRGC9Xs',
        ],
    ];

    /** @return list<array{name: string, jwk: array<string, string>}> */
    private static function refusedKeyCases(): array
    {
        return [
            [
                'name' => 'private member',
                'jwk' => [...TestKeys::jwk('ec'), 'd' => TestKeys::privateMember('ec')],
            ],
            [
                'name' => 'coordinates of the wrong length',
                'jwk' => [
                    'kty' => 'EC',
                    'x' => 'NzIthIA7-RlVfp8-7yiAC2Jn9eQoZbLjwiYUBChxww',
                    'y' => '4W_E7oZatcQ4JP1lF9GjK6l0fHQ5NLW1NvP7Iy3cq9vY',
                    'crv' => 'P-256',
                ],
            ],
            [
                'name' => 'padded coordinate',
                'jwk' => [
                    'kty' => 'EC',
                    'x' => 'NzIthIA7-RlVfp8-7yiAC2Jn9eQoZbLjwiYUBChxw-E=',
                    'y' => 'b8Tuhlq1xDgk_WUX0aMrqXR8dDk0tbU28_sjLdyr29g',
                    'crv' => 'P-256',
                ],
            ],
            [
                'name' => 'RSA exponent of one',
                'jwk' => [
                    'kty' => 'RSA',
                    'n' => 'prKx-hleSEya5DbtkTAnfBaqXtD7H3QFrZY2xe40BL8wSaUBDaszmVN7dzasIlUPxjtbHquSHgSW0bsiy3Am_nb--58cwGn7gI6rFaCdDdtlOL88kAwHYxl-e45ILngNVFxobBZZ0Gmiip0_A3ehcxUmLzj7CQU9QnchiOQok39YpeGGumndgNi2yTKA5EOBfMVwRXVOh8X1MQn8Lv1Hjc8R0I2CXYFwyATYmFU9vBkT9E_S4aKaJlNF4fE2v5NDyLSY9y7e0BkV3UrXremgg9V_A1Lpk68_VRlgemythjUboWbgp959twWZuoZitJRHPisaP9_RUvrnxmgDSUjOvw',
                    'e' => 'AQ',
                ],
            ],
            [
                'name' => 'RSA exponent that is even',
                'jwk' => [
                    'kty' => 'RSA',
                    'n' => 'prKx-hleSEya5DbtkTAnfBaqXtD7H3QFrZY2xe40BL8wSaUBDaszmVN7dzasIlUPxjtbHquSHgSW0bsiy3Am_nb--58cwGn7gI6rFaCdDdtlOL88kAwHYxl-e45ILngNVFxobBZZ0Gmiip0_A3ehcxUmLzj7CQU9QnchiOQok39YpeGGumndgNi2yTKA5EOBfMVwRXVOh8X1MQn8Lv1Hjc8R0I2CXYFwyATYmFU9vBkT9E_S4aKaJlNF4fE2v5NDyLSY9y7e0BkV3UrXremgg9V_A1Lpk68_VRlgemythjUboWbgp959twWZuoZitJRHPisaP9_RUvrnxmgDSUjOvw',
                    'e' => 'BA',
                ],
            ],
        ];
    }

    /** @return array{cases: list<array{name: string, token: string, plaintext: string|null, key?: string}>, privateKeyPem: string, ecPrivateKeyPem: string, weakPrivateKeyPem: string} */
    private static function jwe(): array
    {
        return [
            'cases' => [
                [
                    'name' => 'RSA-OAEP-256 with A256GCM',
                    'token' => TestKeys::jwe('rsa', '{"alg":"RSA-OAEP-256","enc":"A256GCM"}'),
                    'plaintext' => 'hello',
                ],
                [
                    'name' => 'RSA-OAEP-256 with A128CBC-HS256',
                    'token' => TestKeys::jwe('rsa', '{"alg":"RSA-OAEP-256","enc":"A128CBC-HS256"}'),
                    'plaintext' => null,
                ],
                [
                    'name' => 'changed',
                    'token' => TestKeys::changed(TestKeys::jwe('rsa', '{"alg":"RSA-OAEP-256","enc":"A256GCM"}'), 4),
                    'plaintext' => null,
                ],
                [
                    'name' => 'RSA1_5',
                    'token' => TestKeys::jwe('rsa', '{"alg":"RSA1_5","enc":"A256GCM"}', 'hello', ['pkcs1' => true]),
                    'plaintext' => null,
                ],
                [
                    'name' => 'not encrypted',
                    'token' => 'a.b.c',
                    'plaintext' => null,
                ],
                [
                    'name' => 'ECDH-ES+A256KW with A256GCM',
                    'key' => 'ec',
                    'token' => TestKeys::jwe('ec', '{"alg":"ECDH-ES+A256KW","enc":"A256GCM","epk":{epk}}'),
                    'plaintext' => 'hello',
                ],
                [
                    'name' => 'ECDH-ES without key wrap',
                    'key' => 'ec',
                    'token' => TestKeys::jwe('ec', '{"alg":"ECDH-ES","enc":"A256GCM","epk":{epk}}', 'hello', ['direct' => true]),
                    'plaintext' => null,
                ],
                [
                    'name' => 'ECDH-ES+A256KW with A128GCM',
                    'key' => 'ec',
                    'token' => TestKeys::jwe('ec', '{"alg":"ECDH-ES+A256KW","enc":"A128GCM","epk":{epk}}', 'hello', ['cek' => 16]),
                    'plaintext' => null,
                ],
                [
                    'name' => 'apu and apv',
                    'token' => TestKeys::jwe('ec', '{"alg":"ECDH-ES+A256KW","enc":"A256GCM","epk":{epk},"apu":"c2VuZGVy","apv":"cmVjZWl2ZXI"}', 'hello', ['apu' => 'sender', 'apv' => 'receiver']),
                    'key' => 'ec',
                    'plaintext' => 'hello',
                ],
                [
                    'name' => 'white space around the token',
                    'token' => "\n " . TestKeys::jwe('rsa', '{"alg":"RSA-OAEP-256","enc":"A256GCM"}') . " \r\n",
                    'plaintext' => 'hello',
                ],
                [
                    'name' => 'crit that is null',
                    'token' => TestKeys::jwe('rsa', '{"alg":"RSA-OAEP-256","enc":"A256GCM","crit":null}'),
                    'plaintext' => null,
                ],
                [
                    'name' => 'crit that names a header',
                    'token' => TestKeys::jwe('rsa', '{"alg":"RSA-OAEP-256","enc":"A256GCM","crit":["x"],"x":1}'),
                    'plaintext' => null,
                ],
                [
                    'name' => 'zip',
                    'token' => TestKeys::jwe('rsa', '{"alg":"RSA-OAEP-256","enc":"A256GCM","zip":"DEF"}'),
                    'plaintext' => null,
                ],
                [
                    'name' => 'zip that is null',
                    'token' => TestKeys::jwe('rsa', '{"alg":"RSA-OAEP-256","enc":"A256GCM","zip":null}'),
                    'plaintext' => null,
                ],
                [
                    'name' => 'tag of 12 bytes',
                    'token' => substr(TestKeys::jwe('rsa', '{"alg":"RSA-OAEP-256","enc":"A256GCM"}'), 0, -6),
                    'plaintext' => null,
                ],
                [
                    'name' => 'initial value of 16 bytes',
                    'token' => TestKeys::jwe('rsa', '{"alg":"RSA-OAEP-256","enc":"A256GCM"}', 'hello', ['iv' => 16]),
                    'plaintext' => null,
                ],
                [
                    'name' => 'content key of 16 bytes',
                    'token' => TestKeys::jwe('rsa', '{"alg":"RSA-OAEP-256","enc":"A256GCM"}', 'hello', ['cek' => 16]),
                    'plaintext' => null,
                ],
                [
                    'name' => 'alg in lower case',
                    'token' => TestKeys::jwe('rsa', '{"alg":"rsa-oaep-256","enc":"A256GCM"}'),
                    'plaintext' => null,
                ],
                [
                    'name' => 'enc in upper case',
                    'token' => TestKeys::jwe('rsa', '{"alg":"RSA-OAEP-256","ENC":"A256GCM"}'),
                    'plaintext' => null,
                ],
                [
                    'name' => 'four parts',
                    'token' => implode('.', array_slice(explode('.', TestKeys::jwe('rsa', '{"alg":"RSA-OAEP-256","enc":"A256GCM"}')), 0, 4)),
                    'plaintext' => null,
                ],
                [
                    'name' => 'six parts',
                    'token' => TestKeys::jwe('rsa', '{"alg":"RSA-OAEP-256","enc":"A256GCM"}') . '.AAAA',
                    'plaintext' => null,
                ],
                [
                    'name' => 'header that is a list',
                    'token' => TestKeys::jwe('rsa', '[]'),
                    'plaintext' => null,
                ],
                [
                    'name' => 'padding',
                    'token' => TestKeys::jwe('rsa', '{"alg":"RSA-OAEP-256","enc":"A256GCM"}') . '==',
                    'plaintext' => null,
                ],
                [
                    'name' => 'line break in a part',
                    'token' => TestKeys::splitCiphertext(TestKeys::jwe('rsa', '{"alg":"RSA-OAEP-256","enc":"A256GCM"}')),
                    'plaintext' => null,
                ],
                [
                    'name' => 'unused bits set',
                    'token' => TestKeys::unusedBits(TestKeys::jwe('rsa', '{"alg":"RSA-OAEP-256","enc":"A256GCM"}')),
                    'plaintext' => null,
                ],
                [
                    'name' => 'RSA algorithm for an EC key',
                    'token' => TestKeys::jwe('rsa', '{"alg":"RSA-OAEP-256","enc":"A256GCM"}'),
                    'key' => 'ec',
                    'plaintext' => null,
                ],
                [
                    'name' => 'EC algorithm for an RSA key',
                    'token' => TestKeys::jwe('ec', '{"alg":"ECDH-ES+A256KW","enc":"A256GCM","epk":{epk}}'),
                    'plaintext' => null,
                ],
                [
                    'name' => 'epk that is missing',
                    'token' => TestKeys::jwe('ec', '{"alg":"ECDH-ES+A256KW","enc":"A256GCM"}'),
                    'key' => 'ec',
                    'plaintext' => null,
                ],
                [
                    'name' => 'epk of another key type',
                    'token' => TestKeys::jwe('ec', '{"alg":"ECDH-ES+A256KW","enc":"A256GCM","epk":{epk}}', 'hello', ['epk' => ['kty' => 'RSA']]),
                    'key' => 'ec',
                    'plaintext' => null,
                ],
                [
                    'name' => 'epk that names another curve',
                    'token' => TestKeys::jwe('ec', '{"alg":"ECDH-ES+A256KW","enc":"A256GCM","epk":{epk}}', 'hello', ['epk' => ['crv' => 'P-384']]),
                    'key' => 'ec',
                    'plaintext' => null,
                ],
                [
                    'name' => 'epk on P-384',
                    'token' => TestKeys::jwe('ec', '{"alg":"ECDH-ES+A256KW","enc":"A256GCM","epk":{epk}}', 'hello', ['epk' => TestKeys::p384()]),
                    'key' => 'ec',
                    'plaintext' => null,
                ],
                [
                    'name' => 'epk with a private member',
                    'token' => TestKeys::jwe('ec', '{"alg":"ECDH-ES+A256KW","enc":"A256GCM","epk":{epk}}', 'hello', ['epk' => ['d' => TestKeys::encode(random_bytes(32))]]),
                    'key' => 'ec',
                    'plaintext' => null,
                ],
                [
                    'name' => 'epk with a coordinate that is a list',
                    'token' => TestKeys::jwe('ec', '{"alg":"ECDH-ES+A256KW","enc":"A256GCM","epk":{epk}}', 'hello', ['epk' => ['x' => [TestKeys::encode(random_bytes(32))]]]),
                    'key' => 'ec',
                    'plaintext' => null,
                ],
                [
                    'name' => 'epk that is not on the curve',
                    'token' => TestKeys::jwe('ec', '{"alg":"ECDH-ES+A256KW","enc":"A256GCM","epk":{epk}}', 'hello', ['epk' => ['y' => TestKeys::encode(str_repeat("\x01", 32))]]),
                    'key' => 'ec',
                    'plaintext' => null,
                ],
                [
                    'name' => 'wrapped key changed',
                    'token' => TestKeys::changed(TestKeys::jwe('ec', '{"alg":"ECDH-ES+A256KW","enc":"A256GCM","epk":{epk}}'), 1),
                    'key' => 'ec',
                    'plaintext' => null,
                ],
                [
                    'name' => 'apu that is a number',
                    'token' => TestKeys::jwe('ec', '{"alg":"ECDH-ES+A256KW","enc":"A256GCM","epk":{epk},"apu":1}'),
                    'key' => 'ec',
                    'plaintext' => null,
                ],
                [
                    'name' => 'apu that is not base64url',
                    'token' => TestKeys::jwe('ec', '{"alg":"ECDH-ES+A256KW","enc":"A256GCM","epk":{epk},"apu":"!"}'),
                    'key' => 'ec',
                    'plaintext' => null,
                ],
            ],
            'privateKeyPem' => TestKeys::pem('rsa'),
            'ecPrivateKeyPem' => TestKeys::pem('ec'),
            'weakPrivateKeyPem' => TestKeys::pem('weak'),
        ];
    }

    private const int NOW = 1_800_000_000;

    public function testThePublicKeyShowsNoPrivateMember(): void
    {
        $signer = new ZitadelPemSigner(new ZitadelSecret(self::pem(['private_key_type' => OPENSSL_KEYTYPE_EC, 'curve_name' => 'prime256v1'])), 'ES256');
        $jwt = ZitadelJwt::parse(ZitadelJwt::sign($signer, ['sub' => 'ada']));

        $jwt->verify($signer->publicKey(), ZitadelStandardAlgorithms::all());
        self::assertArrayNotHasKey('d', $signer->publicKey()->toJwk());
    }

    /** @param array<string, mixed>|null $options no options for a name that is no algorithm */
    #[DataProvider('algorithms')]
    public function testSignAndVerifyEveryAlgorithm(string $name, ?array $options): void
    {
        if ($options === null) {
            self::assertNull(ZitadelStandardAlgorithms::named($name));
            self::assertCount(5, ZitadelStandardAlgorithms::all());

            return;
        }
        $other = new ZitadelPemSigner(new ZitadelSecret(self::pem(['private_key_type' => OPENSSL_KEYTYPE_EC, 'curve_name' => 'prime256v1'])), 'ES256');
        $signer = new ZitadelPemSigner(new ZitadelSecret(self::pem($options)), $name);
        $jwt = ZitadelJwt::parse(ZitadelJwt::sign($signer, ['sub' => 'ada']));

        $jwt->verify($signer->publicKey(), ZitadelStandardAlgorithms::all());
        $jwt->verify(ZitadelPublicKey::fromJwk($signer->publicKey()->toJwk()), ZitadelStandardAlgorithms::all());
        self::assertSame('ada', $jwt->claims->string('sub'));
        $algorithm = ZitadelStandardAlgorithms::named($name);
        $signature = $signer->sign('data');
        self::assertTrue($algorithm?->verify($signer->publicKey(), 'data', $signature));
        self::assertFalse($algorithm->verify($signer->publicKey(), 'other', $signature));
        $this->expectException(ZitadelTokenInvalidException::class);
        $jwt->verify($other->publicKey(), ZitadelStandardAlgorithms::all());
    }

    /** @return iterable<string, array{string, array<string, mixed>|null}> */
    public static function algorithms(): iterable
    {
        $rsa = ['private_key_type' => OPENSSL_KEYTYPE_RSA, 'private_key_bits' => 2048];
        yield 'RS256' => ['RS256', $rsa];
        yield 'ES256' => ['ES256', ['private_key_type' => OPENSSL_KEYTYPE_EC, 'curve_name' => 'prime256v1']];
        yield 'ES384' => ['ES384', ['private_key_type' => OPENSSL_KEYTYPE_EC, 'curve_name' => 'secp384r1']];
        yield 'EdDSA' => ['EdDSA', ['private_key_type' => OPENSSL_KEYTYPE_ED25519]];
        yield 'HS256 is not one' => ['HS256', null];
        yield 'none is not one' => ['none', null];
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('verifyRefusesNoneAndCriticalCases')]
    public function testVerifyRefusesNoneAndCritical(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function verifyRefusesNoneAndCriticalCases(): iterable
    {
        yield 'none' => [static function (self $t): void {
            $t->refusesToVerify(Base64Url::encode('{"alg":"none"}') . '.' . Base64Url::encode('{}') . '.');
        }];
        yield 'changed' => [static function (self $t): void {
            [$header, , $signature] = explode('.', $t->issuer->sign(['sub' => 'u'], self::NOW));
            $t->refusesToVerify($header . '.' . Base64Url::encode('{"sub":"admin"}') . '.' . $signature);
        }];
        yield 'critical' => [static function (self $t): void {
            $t->refusesToVerify(ZitadelJwt::sign($t->issuer->signer, [], ['crit' => ['x']]));
        }];
    }

    private function refusesToVerify(string $token): void
    {
        try {
            ZitadelJwt::parse($token)->verify($this->issuer->signer->publicKey(), ZitadelStandardAlgorithms::all());
            self::fail('The token was accepted.');
        } catch (ZitadelTokenInvalidException $e) {
            self::assertStringNotContainsString($token, $e->getMessage());
        }
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('parseRefusesBadTokensCases')]
    public function testParseRefusesBadTokens(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function parseRefusesBadTokensCases(): iterable
    {
        yield 'empty' => [static function (self $t): void {
            $t->expectException(ZitadelTokenInvalidException::class);
            ZitadelJwt::parse('');
        }];
        yield 'a.b' => [static function (self $t): void {
            $t->expectException(ZitadelTokenInvalidException::class);
            ZitadelJwt::parse('a.b');
        }];
        yield 'a.b.c' => [static function (self $t): void {
            $t->expectException(ZitadelTokenInvalidException::class);
            ZitadelJwt::parse('a.b.c');
        }];
        yield 'e30.bnVsbA.x' => [static function (self $t): void {
            $t->expectException(ZitadelTokenInvalidException::class);
            ZitadelJwt::parse('e30.bnVsbA.x');
        }];
        yield 'opaque' => [static function (self $t): void {
            $t->expectException(ZitadelTokenInvalidException::class);
            ZitadelJwt::parse('opaque');
        }];
        yield 'a symmetric key' => [static function (self $t): void {
            $t->expectException(ZitadelTokenInvalidException::class);
            ZitadelPublicKey::fromJwk(['kty' => 'oct', 'k' => TestKeys::encode(random_bytes(32))]);
        }];
    }

    /** @param array<string, mixed> $claims */
    #[DataProvider('times')]
    public function testCheckTime(array $claims, ?string $expected): void
    {
        $now = self::NOW;
        $jwt = ZitadelJwt::parse($this->issuer->sign(['aud' => 'api', ...$claims], $now));
        $thrown = null;
        try {
            $jwt->validate($this->issuer->issuer, [new ZitadelAudience('api')], $now, 'at+jwt', 60);
        } catch (ZitadelAuthException $e) {
            $thrown = $e::class;
        }

        self::assertSame($expected, $thrown);
        self::assertSame('fake-1', $jwt->keyId()?->value);
    }

    public function testATokenOfAnotherTypeIsRefused(): void
    {
        $jwt = ZitadelJwt::parse($this->issuer->sign(['aud' => 'api', 'exp' => self::NOW + 100], self::NOW, 'JWT'));

        $this->expectException(ZitadelTokenInvalidException::class);
        $jwt->validate($this->issuer->issuer, [new ZitadelAudience('api')], self::NOW, 'at+jwt', 60);
    }

    /** @return iterable<string, array{array<string, mixed>, ?class-string<ZitadelAuthException>}> */
    public static function times(): iterable
    {
        $now = self::NOW;
        yield 'ok' => [['exp' => $now + 100], null];
        yield 'leeway' => [['exp' => $now - 10], null];
        yield 'expired' => [['exp' => $now - 100], ZitadelTokenExpiredException::class];
        yield 'no exp' => [['exp' => null], ZitadelTokenInvalidException::class];
        yield 'not before' => [['exp' => $now + 1000, 'nbf' => $now + 500], ZitadelTokenInvalidException::class];
        yield 'future iat' => [['exp' => $now + 1000, 'iat' => $now + 500], ZitadelTokenInvalidException::class];
        yield 'issuer' => [['iss' => 'https://evil.example.com'], ZitadelTokenInvalidException::class];
        yield 'audience' => [['aud' => 'other'], ZitadelTokenInvalidException::class];
        yield 'an audience list' => [['aud' => ['api'], 'sub' => 'u'], null];
        yield 'a future iat within the leeway' => [['exp' => $now - 10, 'iat' => $now + 10], null];
    }


    /** @param \Closure(self): void $case */
    #[DataProvider('claimsCases')]
    public function testClaims(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function claimsCases(): iterable
    {
        yield 'a list' => [static function (self $t): void {
            $claims = new ZitadelClaims(['aud' => ['a', 'b'], 'sub' => 'x', 'one' => 'y', 'n' => 5, 'e' => '', 'm' => ['k' => 1]]);

            self::assertCount(2, $claims->strings('aud'));
        }];
        yield 'a string' => [static function (self $t): void {
            $claims = new ZitadelClaims(['aud' => ['a', 'b'], 'sub' => 'x', 'one' => 'y', 'n' => 5, 'e' => '', 'm' => ['k' => 1]]);

            self::assertSame('x', $claims->string('sub'));
        }];
        yield 'one string as a list' => [static function (self $t): void {
            $claims = new ZitadelClaims(['aud' => ['a', 'b'], 'sub' => 'x', 'one' => 'y', 'n' => 5, 'e' => '', 'm' => ['k' => 1]]);

            self::assertSame(['y'], $claims->strings('one'));
        }];
        yield 'a missing list' => [static function (self $t): void {
            $claims = new ZitadelClaims(['aud' => ['a', 'b'], 'sub' => 'x', 'one' => 'y', 'n' => 5, 'e' => '', 'm' => ['k' => 1]]);

            self::assertSame([], $claims->strings('none'));
        }];
        yield 'a number is no string' => [static function (self $t): void {
            $claims = new ZitadelClaims(['aud' => ['a', 'b'], 'sub' => 'x', 'one' => 'y', 'n' => 5, 'e' => '', 'm' => ['k' => 1]]);

            self::assertNull($claims->string('n'));
        }];
        yield 'an empty string' => [static function (self $t): void {
            $claims = new ZitadelClaims(['aud' => ['a', 'b'], 'sub' => 'x', 'one' => 'y', 'n' => 5, 'e' => '', 'm' => ['k' => 1]]);

            self::assertNull($claims->string('e'));
        }];
        yield 'a time' => [static function (self $t): void {
            $claims = new ZitadelClaims(['aud' => ['a', 'b'], 'sub' => 'x', 'one' => 'y', 'n' => 5, 'e' => '', 'm' => ['k' => 1]]);

            self::assertSame(5, $claims->time('n'));
        }];
        yield 'a string is no time' => [static function (self $t): void {
            $claims = new ZitadelClaims(['aud' => ['a', 'b'], 'sub' => 'x', 'one' => 'y', 'n' => 5, 'e' => '', 'm' => ['k' => 1]]);

            self::assertNull($claims->time('sub'));
        }];
        yield 'a map' => [static function (self $t): void {
            $claims = new ZitadelClaims(['aud' => ['a', 'b'], 'sub' => 'x', 'one' => 'y', 'n' => 5, 'e' => '', 'm' => ['k' => 1]]);

            self::assertSame(['k' => 1], $claims->map('m'));
        }];
        yield 'a string is no map' => [static function (self $t): void {
            $claims = new ZitadelClaims(['aud' => ['a', 'b'], 'sub' => 'x', 'one' => 'y', 'n' => 5, 'e' => '', 'm' => ['k' => 1]]);

            self::assertNull($claims->map('sub'));
        }];
        yield 'a missing claim' => [static function (self $t): void {
            $claims = new ZitadelClaims(['aud' => ['a', 'b'], 'sub' => 'x', 'one' => 'y', 'n' => 5, 'e' => '', 'm' => ['k' => 1]]);

            self::assertNull($claims->get('nope'));
        }];
        yield 'all claims' => [static function (self $t): void {
            $claims = new ZitadelClaims(['aud' => ['a', 'b'], 'sub' => 'x', 'one' => 'y', 'n' => 5, 'e' => '', 'm' => ['k' => 1]]);

            self::assertCount(6, $claims->all());
        }];
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('signerRefusesWrongAlgorithmCases')]
    public function testSignerRefusesWrongAlgorithm(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function signerRefusesWrongAlgorithmCases(): iterable
    {
        yield 'another type' => [static function (self $t): void {
            $ec = self::pem(['private_key_type' => OPENSSL_KEYTYPE_EC, 'curve_name' => 'prime256v1']);
            $t->expectException(ZitadelConfigInvalidException::class);
            new ZitadelPemSigner(new ZitadelSecret($ec), 'RS256');
        }];
        yield 'not a key' => [static function (self $t): void {
            $t->expectException(ZitadelConfigInvalidException::class);
            new ZitadelPemSigner(new ZitadelSecret('not a key'), 'RS256');
        }];
        yield 'a signature of another algorithm' => [static function (self $t): void {
            $ec = self::pem(['private_key_type' => OPENSSL_KEYTYPE_EC, 'curve_name' => 'prime256v1']);
            $signer = new ZitadelPemSigner(new ZitadelSecret($ec), 'ES256');
            self::assertFalse(ZitadelStandardAlgorithms::named('RS256')?->verify($signer->publicKey(), 'd', $signer->sign('d')));
        }];
        yield 'an RSA key of fewer than 2048 bits' => [static function (self $t): void {
            $t->expectException(ZitadelConfigInvalidException::class);
            new ZitadelPemSigner(new ZitadelSecret(self::pem(['private_key_type' => OPENSSL_KEYTYPE_RSA, 'private_key_bits' => 1024])), 'RS256');
        }];
        yield 'a signature of other data' => [static function (self $t): void {
            $ec = self::pem(['private_key_type' => OPENSSL_KEYTYPE_EC, 'curve_name' => 'prime256v1']);
            $signer = new ZitadelPemSigner(new ZitadelSecret($ec), 'ES256');
            self::assertFalse(ZitadelStandardAlgorithms::named('ES256')?->verify($signer->publicKey(), 'other', $signer->sign('d')));
        }];
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('keyFileSignerCases')]
    public function testKeyFileSigner(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function keyFileSignerCases(): iterable
    {
        yield 'a service account' => [static function (self $t): void {
            $pem = self::pem(['private_key_type' => OPENSSL_KEYTYPE_RSA, 'private_key_bits' => 2048]);
            $file = json_encode(['type' => 'serviceaccount', 'keyId' => '7', 'userId' => '42', 'key' => $pem], JSON_THROW_ON_ERROR);
            $signer = new ZitadelKeyFileSigner(new ZitadelSecret($file));

            self::assertSame('42', $signer->subject());
            self::assertSame('42', $signer->userId->value);
            self::assertSame('7', $signer->publicKey()->keyId?->value);
            self::assertSame(256, strlen($signer->sign('x')));
        }];
        yield 'an application' => [static function (self $t): void {
            $pem = self::pem(['private_key_type' => OPENSSL_KEYTYPE_RSA, 'private_key_bits' => 2048]);
            $application = json_encode(['type' => 'application', 'keyId' => 'k', 'key' => $pem, 'clientId' => 'web'], JSON_THROW_ON_ERROR);

            self::assertSame('web', new ZitadelKeyFileSigner(new ZitadelSecret($application))->subject());
        }];
        yield 'no JSON' => [static function (self $t): void {
            $t->expectException(ZitadelConfigInvalidException::class);
            new ZitadelKeyFileSigner(new ZitadelSecret('{'));
        }];
        yield 'an empty object' => [static function (self $t): void {
            $t->expectException(ZitadelConfigInvalidException::class);
            new ZitadelKeyFileSigner(new ZitadelSecret('{}'));
        }];
        yield 'a key that is none' => [static function (self $t): void {
            $t->expectException(ZitadelConfigInvalidException::class);
            new ZitadelKeyFileSigner(new ZitadelSecret('{"keyId":"1","userId":"2","key":"x"}'));
        }];
        yield 'a JSON null' => [static function (self $t): void {
            $t->expectException(ZitadelConfigInvalidException::class);
            new ZitadelKeyFileSigner(new ZitadelSecret('null'));
        }];
        yield 'a file that is missing' => [static function (self $t): void {
            $t->expectException(ZitadelConfigInvalidException::class);
            ZitadelKeyFileSigner::open('does-not-exist.json');
        }];
        yield 'a ZITADEL key file with a PKCS#1 key' => [static function (self $t): void {
            $file = json_encode(['type' => 'serviceaccount', 'keyId' => '7', 'userId' => 'svc', 'key' => self::pkcs1()], JSON_THROW_ON_ERROR);
            $signer = new ZitadelKeyFileSigner(new ZitadelSecret($file));

            self::assertSame('svc', $signer->subject());
            ZitadelJwt::parse(ZitadelJwt::sign($signer, ['sub' => 'ada']))->verify($signer->publicKey(), ZitadelStandardAlgorithms::all());
        }];
        yield 'a file with a key of the service account' => [static function (self $t): void {
            $path = tempnam(sys_get_temp_dir(), 'key');
            self::assertIsString($path);
            try {
                file_put_contents($path, json_encode(['type' => 'serviceaccount', 'keyId' => 'k', 'userId' => 'u', 'key' => self::pkcs1()], JSON_THROW_ON_ERROR));
                $signer = ZitadelKeyFileSigner::open($path);

                self::assertSame('u', $signer->subject());
                self::assertSame(256, strlen($signer->sign('x')));
            } finally {
                unlink($path);
            }
        }];
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('PEMDecrypterCases')]
    public function testPEMDecrypter(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function PEMDecrypterCases(): iterable
    {
        yield 'opens the vectors of the EC key' => [static function (self $t): void {
            $opened = [];
            foreach (self::jwe()['cases'] as $case) {
                if (($case['key'] ?? null) === 'ec' && $case['plaintext'] !== null) {
                    $opened[] = ZitadelPemDecrypter::fromPem(self::jwe()['ecPrivateKeyPem'])->decrypt($case['token'])
                        === $case['plaintext'];
                }
            }

            self::assertContains(true, $opened);
            self::assertNotContains(false, $opened);
        }];
        yield 'an RSA key of fewer than 2048 bits' => [static function (self $t): void {
            $t->expectException(ZitadelConfigInvalidException::class);
            ZitadelPemDecrypter::fromPem(self::jwe()['weakPrivateKeyPem']);
        }];
        yield 'a text that is no key' => [static function (self $t): void {
            $t->expectException(ZitadelConfigInvalidException::class);
            ZitadelPemDecrypter::fromPem('not a key');
        }];
        yield 'a file that is missing' => [static function (self $t): void {
            $t->expectException(ZitadelConfigInvalidException::class);
            ZitadelPemDecrypter::fromFile(__DIR__ . '/missing.pem');
        }];
        yield 'a token that is none' => [static function (self $t): void {
            $t->expectException(ZitadelTokenInvalidException::class);
            ZitadelPemDecrypter::fromPem(self::jwe()['privateKeyPem'])->decrypt('junk');
        }];
    }

    #[TestWith(['none'], 'none')]
    #[TestWith(['None'], 'none in capitals')]
    #[TestWith(['HS256'], 'HS256')]
    public function testAnOwnAlgorithmWithABlockedNameIsRefused(string $name): void
    {
        $algorithm = new readonly class ($name) implements ZitadelAlgorithmInterface {
            public function __construct(private string $name) {}

            #[\Override]
            public function name(): string
            {
                return $this->name;
            }

            #[\Override]
            public function verify(ZitadelPublicKey $key, string $data, string $signature): bool
            {
                return true;
            }
        };
        $jwt = ZitadelJwt::parse(Base64Url::encode(Json::encode(['alg' => $name])) . '.' . Base64Url::encode('{}') . '.');

        $this->expectException(ZitadelTokenInvalidException::class);

        $jwt->verify($this->issuer->signer->publicKey(), [$algorithm]);
    }

    /**
     * @param array<string, mixed> $claims
     * @param class-string<\Throwable>|null $expected
     */
    #[TestWith([['exp' => self::NOW + 100, 'nbf' => -1, 'iat' => -1], null], 'a negative not before')]
    #[TestWith([['exp' => -1], ZitadelTokenExpiredException::class], 'a negative expiry')]
    #[TestWith([['exp' => self::NOW + 100, 'nbf' => self::NOW + 60.5], ZitadelTokenInvalidException::class], 'a fraction of a second')]
    #[TestWith([['exp' => 1, 'aud' => 'other'], ZitadelTokenExpiredException::class], 'expired and for another audience')]
    #[TestWith([['exp' => self::NOW + 100, 'aud' => ['x' => 'api']], ZitadelTokenInvalidException::class], 'an audience that is an object')]
    public function testCheckTimeReadsNumbersAsNodeDoes(array $claims, ?string $expected): void
    {
        $header = Base64Url::encode('{"alg":"ES256"}');
        $payload = Base64Url::encode(Json::encode([...['iss' => 'https://i.test', 'aud' => 'api'], ...$claims]));
        $jwt = ZitadelJwt::parse($header . '.' . $payload . '.');
        if ($expected !== null) {
            $this->expectException($expected);
        }

        $jwt->validate(new ZitadelIssuer('https://i.test'), [new ZitadelAudience('api')], self::NOW);

        $this->addToAssertionCount(1);
    }

    public function testAnEmptyKeyIdDoesNotMatchAKeyWithAnId(): void
    {
        $key = openssl_pkey_new(['private_key_type' => OPENSSL_KEYTYPE_EC, 'curve_name' => 'prime256v1']);
        self::assertNotFalse($key);
        openssl_pkey_export($key, $pem);
        self::assertIsString($pem);
        $signer = new ZitadelPemSigner(new ZitadelSecret($pem), 'ES256');
        $public = $signer->publicKey();
        $jwt = ZitadelJwt::parse(ZitadelJwt::sign($signer, ['sub' => 'u'], ['kid' => '']));
        $this->expectException(ZitadelTokenInvalidException::class);

        $jwt->verify(new ZitadelPublicKey($public->pem, 'ES256', new ZitadelKeyId('a')), ZitadelStandardAlgorithms::all());
    }

    public function testAShortCoordinateIsRefused(): void
    {
        do {
            $key = openssl_pkey_new(['private_key_type' => OPENSSL_KEYTYPE_EC, 'curve_name' => 'prime256v1']);
            self::assertNotFalse($key);
            $details = openssl_pkey_get_details($key);
            self::assertIsArray($details);
            self::assertIsArray($details['ec']);
            self::assertIsString($details['ec']['x']);
            self::assertIsString($details['ec']['y']);
            $x = ltrim($details['ec']['x'], "\0");
        } while (strlen($x) === 32);
        $jwk = ['kty' => 'EC', 'crv' => 'P-256', 'x' => Base64Url::encode($x), 'y' => Base64Url::encode($details['ec']['y'])];
        $this->expectException(ZitadelTokenInvalidException::class);

        ZitadelPublicKey::fromJwk($jwk);
    }

    public function testASec1KeyIsRefusedByTheSigner(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelPemSigner(new ZitadelSecret(self::sec1()), 'ES256');
    }

    public function testASec1KeyIsRefusedByTheDecrypter(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        ZitadelPemDecrypter::fromPem(self::sec1());
    }

    /** The SEC 1 form of a new P-256 key, as `openssl ecparam -genkey` writes it. */
    private static function sec1(): string
    {
        $key = openssl_pkey_new(['private_key_type' => OPENSSL_KEYTYPE_EC, 'curve_name' => 'prime256v1']);
        self::assertNotFalse($key);
        $details = openssl_pkey_get_details($key);
        self::assertIsArray($details);
        self::assertIsArray($details['ec']);
        self::assertIsString($details['ec']['d']);
        $der = "\x30\x31\x02\x01\x01\x04\x20" . str_pad($details['ec']['d'], 32, "\0", STR_PAD_LEFT)
            . "\xa0\x0a\x06\x08\x2a\x86\x48\xce\x3d\x03\x01\x07";

        return sprintf("-----BEGIN %1\$s-----\n%2\$s-----END %1\$s-----\n", 'EC PRIVATE KEY', chunk_split(base64_encode($der), 64, "\n"));
    }

    /** @param array<string, string> $jwk */
    #[DataProvider('thumbprints')]
    public function testThumbprintRFC7638Vector(array $jwk, string $thumbprint): void
    {
        self::assertSame($thumbprint, ZitadelThumbprint::of(ZitadelPublicKey::fromJwk($jwk)));
    }

    /** @return iterable<string, array{array<string, string>, string}> */
    public static function thumbprints(): iterable
    {
        yield 'RFC 7638' => [[
            'kty' => 'RSA',
            'n' => '0vx7agoebGcQSuuPiLJXZptN9nndrQmbXEps2aiAFbWhM78LhWx4cbbfAAtVT86zwu1RK7aPFFxuhDR1L6tSoc_BJECPebWKRXjBZCiFV4n3oknjhMstn64tZ_2W-5JsGY4Hc5n9yBXArwl93lqt7_RN5w6Cf0h4QyQ5v-65YGjQR0_FDW2QvzqY368QQMicAtaSqzs8KJZgnYb9c7d0zgdAZHzu6qMQvRL5hajrn1n91CbOpbISD08qNLyrdkt-bFTWhAI4vMQFh6WeZu0fM4lFd2NcRwr3XPksINHaQ-G_xBniIqbw0Ls1jF44-csFCur-kEgU8awapJzKnqDKgw',
            'e' => 'AQAB',
        ], 'NzbLsXh8uDCcd-6MNwXF4W_7noWXFZAfHkxZsRGC9Xs'];
        yield 'RFC 8037' => [['kty' => 'OKP', 'crv' => 'Ed25519', 'x' => '11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHURo'], 'kPrK_qmxVWaYVA9wwBF6Iuo3vVzz7TxHCTwXBygrS4k'];
    }

    /** @param array<string, mixed> $case */
    #[DataProvider('thumbprintCases')]
    public function testThumbprintVectors(array $case): void
    {
        self::assertSame($case['thumbprint'], ZitadelThumbprint::of(ZitadelPublicKey::fromJwk(Json::map($case['jwk']) ?? [])));
    }

    /** @param array<string, mixed> $case */
    #[DataProvider('refusedKeys')]
    public function testRefusedKeys(array $case): void
    {
        $this->expectException(ZitadelTokenInvalidException::class);
        ZitadelPublicKey::fromJwk(Json::map($case['jwk']) ?? []);
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function refusedKeys(): iterable
    {
        foreach (self::refusedKeyCases() as $name => $case) {
            yield (string) $name => [$case];
        }
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function thumbprintCases(): iterable
    {
        foreach (self::THUMBPRINT as $name => $case) {
            yield (string) $name => [$case];
        }
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function shared(): iterable
    {
        foreach (self::jwe()['cases'] as $case) {
            yield $case['name'] => [$case];
        }
    }

    /** @param array<string, mixed> $case */
    #[DataProvider('shared')]
    public function testJWEVectors(array $case): void
    {
        $pem = self::jwe()[($case['key'] ?? null) === 'ec' ? 'ecPrivateKeyPem' : 'privateKeyPem'];
        if ($case['plaintext'] === null) {
            $this->expectException(ZitadelTokenInvalidException::class);
        }
        $token = $case['token'];
        assert(is_string($token));

        self::assertSame($case['plaintext'], ZitadelPemDecrypter::fromPem($pem)->decrypt($token));
    }

    private static function pkcs1(): string
    {
        $key = openssl_pkey_new(['private_key_type' => OPENSSL_KEYTYPE_RSA, 'private_key_bits' => 2048]);
        self::assertNotFalse($key);
        $rsa = openssl_pkey_get_details($key)['rsa'] ?? [];
        self::assertIsArray($rsa);
        $numbers = [];
        foreach (['n', 'e', 'd', 'p', 'q', 'dmp1', 'dmq1', 'iqmp'] as $part) {
            $number = $rsa[$part] ?? null;
            assert(is_string($number));
            $numbers[] = Der::integer($number);
        }
        $der = Der::sequence(Der::integer("\0"), ...$numbers);

        return "-----BEGIN RSA PRIVATE KEY-----\n" . chunk_split(base64_encode($der), 64, "\n") . "-----END RSA PRIVATE KEY-----\n";
    }

    /** @param array<string, mixed> $options */
    private static function pem(array $options): string
    {
        $key = openssl_pkey_new($options);
        self::assertNotFalse($key);
        openssl_pkey_export($key, $pem);
        self::assertIsString($pem);

        return $pem;
    }
}
