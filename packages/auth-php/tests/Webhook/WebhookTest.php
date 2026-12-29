<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Webhook;

use Nyholm\Psr7\Response;
use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\Attributes\TestWith;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Failure\ZitadelWebhookInvalidException;
use Zitadel\Auth\Jose\ZitadelJwt;
use Zitadel\Auth\Jose\ZitadelPemDecrypter;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Testkit\ZitadelScriptedTransport;
use Zitadel\Auth\Tests\AuthTestCase;
use Zitadel\Auth\Webhook\ZitadelWebhookVerifier;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

final class WebhookTest extends AuthTestCase
{
    private const array WEBHOOK = [
        'cases' => [
            [
                'name' => 'valid',
                'header' => 't=1800000000,v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592ddc938f60a615da213dedd1a3',
                'body' => '{"event":"user.created"}',
                'valid' => true,
            ],
            [
                'name' => 'second signature matches',
                'header' => 't=1800000000,v1=00,v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592ddc938f60a615da213dedd1a3',
                'body' => '{"event":"user.created"}',
                'valid' => true,
            ],
            [
                'name' => 'changed body',
                'header' => 't=1800000000,v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592ddc938f60a615da213dedd1a3',
                'body' => '{"event":"user.created"} ',
                'valid' => false,
            ],
            [
                'name' => 'old',
                'header' => 't=1799999699,v1=579a357686e0a21dc7339e2f8b8c90a405127fda915de0b72ef6202b51ca2aea',
                'body' => '{"event":"user.created"}',
                'valid' => false,
            ],
            [
                'name' => 'future',
                'header' => 't=1800000301,v1=0309d909d848bec6902b7135f2372c751e5dbecc5e3a971fc27a8f6143dbbc67',
                'body' => '{"event":"user.created"}',
                'valid' => false,
            ],
            [
                'name' => 'no time',
                'header' => 'v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592ddc938f60a615da213dedd1a3',
                'body' => '{"event":"user.created"}',
                'valid' => false,
            ],
            [
                'name' => 'no signature',
                'header' => 't=1800000000',
                'body' => '{"event":"user.created"}',
                'valid' => false,
            ],
            [
                'name' => 'not JSON',
                'header' => 't=1800000000,v1=adc4ba224346f38053231b23e084113196a32df10ad1bca69b8a664b1b2aeae5',
                'body' => 'x',
                'valid' => false,
            ],
        ],
        'headerName' => 'ZITADEL-Signature',
        'now' => 1800000000,
        'secret' => '0123456789abcdef0123456789abcdef',
        'toleranceSeconds' => 300,
    ];

    #[DataProvider('callsProvider')]
    public function testVerify(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function callsProvider(): iterable
    {
        yield 'returns the signed body' => [static function (self $t): void {
            $request = $t->signed('{"a":1}', $t->clock->now()->getTimestamp());
            self::assertSame('{"a":1}', $t->verifier()->verify($request));
            self::assertSame('{"a":1}', (string) $request->getBody(), 'the body can still be read');
        }];
        yield 'refuses: wrong key' => [self::refusing(static fn(self $t, ZitadelWebhookVerifier $v, int $now): ServerRequest => $t->signed('{}', $now, 'other'))];
        yield 'refuses: missing' => [self::refusing(static fn(self $t, ZitadelWebhookVerifier $v, int $now): ServerRequest => $t->signed('{}', $now)->withoutHeader('ZITADEL-Signature'))];
        yield 'refuses: not an object' => [self::refusing(static fn(self $t, ZitadelWebhookVerifier $v, int $now): ServerRequest => $t->signed('[]', $now))];
        yield 'refuses: no signature of many matches' => [self::refusing(static fn(self $t, ZitadelWebhookVerifier $v, int $now): ServerRequest => $t->signed('{}', $now)->withHeader('ZITADEL-Signature', "t={$now},v1=00,v1=01"))];
        yield 'records the key of every library' => [static function (self $t): void {
            $now = $t->clock->now()->getTimestamp();
            $t->verifier()->verify($t->signed('{"a":1}', $now));
            $b64 = static fn(string $value): string => rtrim(strtr(base64_encode(hash('sha256', $value, true)), '+/', '-_'), '=');
            self::assertNotNull($t->cache->get('zitadel:replay:webhook:' . $b64($b64($now . '.{"a":1}'))));
        }];
        yield 'no verifier without replay protection' => [static function (): void {
            $parameter = new \ReflectionMethod(ZitadelWebhookVerifier::class, '__construct')->getParameters()[2];
            self::assertSame('replay', $parameter->getName());
            self::assertFalse($parameter->isOptional());
            self::assertFalse($parameter->allowsNull());
        }];
        yield 'an empty key' => [static function (self $t): void {
            $t->expectException(ZitadelConfigInvalidException::class);
            new ZitadelWebhookVerifier(new ZitadelSecret(''), $t->clock, $t->cache);
        }];
    }

    /** The header is not signed, so a captured call with one more value in it is the same call. */
    #[DataProvider('refusedCallsProvider')]
    public function testRefusesACall(string $body, string $signed, int $age): void
    {
        $now = $this->clock->now()->getTimestamp();
        $request = $this->signed($signed, $now - $age)->withBody(\Nyholm\Psr7\Stream::create($body));
        $this->expectException(ZitadelWebhookInvalidException::class);

        $this->verifier()->verify($request);
    }

    /** @return iterable<string, array{string, string, int}> */
    public static function refusedCallsProvider(): iterable
    {
        yield 'refuses a changed call' => ['b', 'a', 0];
        yield 'refuses a old call' => ['a', 'a', 301];
        yield 'refuses a from the future call' => ['a', 'a', -301];
        yield 'refuses a too large call' => [str_repeat('a', 1_048_576 + 1), str_repeat('a', 1_048_576 + 1), 0];
        yield 'refuses a encrypted without a decrypter call' => ['a.b.c.d.e', 'a.b.c.d.e', 0];
        yield 'is refused' => ['nonsense', 'nonsense', 0];
    }

    public function testIsRefusedWhenTheHeaderHasOneMoreSignature(): void
    {
        $verifier = $this->verifier();
        $request = $this->signed('{}', $this->clock->now()->getTimestamp());
        $verifier->verify($request);
        $this->expectException(ZitadelWebhookInvalidException::class);

        $verifier->verify($request->withHeader('ZITADEL-Signature', $request->getHeaderLine('ZITADEL-Signature') . ',v1=00'));
    }

    /** A call with a time ahead of this clock stays fresh for twice the tolerance. */
    public function testIsRefusedAtTheLastMomentOfItsWindow(): void
    {
        $verifier = $this->verifier();
        $request = $this->signed('{}', $this->clock->now()->getTimestamp() + 300);
        $verifier->verify($request);
        $this->clock->advance(600);
        $this->expectExceptionMessage('received before');

        $verifier->verify($request);
    }

    public function testPassesWhenOneOfManySignaturesMatches(): void
    {
        $now = $this->clock->now()->getTimestamp();
        $mac = hash_hmac('sha256', $now . '.{}', 'key');
        $request = $this->signed('{}', $now)->withHeader('ZITADEL-Signature', "t={$now},{$this->nearMiss($mac)},v1=00,v1={$mac}");

        self::assertSame('{}', $this->verifier()->verify($request));
    }

    public function testIsRefusedWhenNoneOfManySignaturesMatches(): void
    {
        $now = $this->clock->now()->getTimestamp();
        $near = $this->nearMiss(hash_hmac('sha256', $now . '.{}', 'key'));
        $request = $this->signed('{}', $now)->withHeader('ZITADEL-Signature', "t={$now},{$near},v1=00,{$near}");
        $this->expectException(ZitadelWebhookInvalidException::class);

        $this->verifier()->verify($request);
    }

    public function testOpensAnEncryptedBodyOnlyWithAGoodSignatureInside(): void
    {
        $now = $this->clock->now()->getTimestamp();
        $inner = ZitadelJwt::sign($this->issuer->signer, ['a' => 1]);
        $other = ZitadelJwt::sign($this->otherIssuer()->signer, ['a' => 1]);

        self::assertSame('{"a":1}', $this->encryptingVerifier()->verify($this->signed($this->encrypted($inner), $now)));

        $this->expectException(ZitadelWebhookInvalidException::class);

        $this->encryptingVerifier()->verify($this->signed($this->encrypted($other), $now));
    }

    public function testRefusesARepeatedCallAndOneWithoutASignature(): void
    {
        $now = $this->clock->now()->getTimestamp();
        $verifier = $this->verifier();
        $verifier->verify($this->signed('{}', $now));

        try {
            $verifier->verify($this->signed('{}', $now));
            self::fail('a repeated call was accepted');
        } catch (ZitadelWebhookInvalidException $error) {
            self::assertInstanceOf(ZitadelWebhookInvalidException::class, $error);
        }

        try {
            $verifier->verify(new ServerRequest('POST', '/hook', [], 'a'));
            self::fail('a call without a signature was accepted');
        } catch (ZitadelWebhookInvalidException $error) {
            self::assertInstanceOf(ZitadelWebhookInvalidException::class, $error);
        }
    }

    public function testRefusesARepeatedCallWithoutAConfiguredGuard(): void
    {
        $now = $this->clock->now()->getTimestamp();
        $verifier = $this->verifier();
        $verifier->verify($this->signed('{"a":1}', $now));
        $request = $this->signed('{"a":1}', $now);
        $this->expectException(ZitadelWebhookInvalidException::class);

        $verifier->verify($request);
    }

    public function testRefusesAWrongTolerance(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelWebhookVerifier(new ZitadelSecret('key'), $this->clock, $this->cache, toleranceSeconds: 0);
    }

    public function testPassesOnThatTheKeysCannotBeReadNow(): void
    {
        $now = $this->clock->now()->getTimestamp();
        $token = $this->issuer->sign(['sub' => 'u'], $now, 'JWT');
        $down = new ZitadelAuth(
            $this->config(),
            ZitadelHttpClient::from(new ZitadelScriptedTransport(static fn(): Response => new Response(503)), $this->factory),
            new ZitadelMemoryCache(clock: $this->clock),
            new ZitadelAuthOptions(clock: $this->clock),
        );
        $verifier = new ZitadelWebhookVerifier(
            new ZitadelSecret('key'),
            $this->clock,
            new ZitadelMemoryCache(clock: $this->clock),
            decrypter: ZitadelPemDecrypter::fromPem(self::pem()),
            issuerKeys: $down->keys,
        );
        $this->expectException(ZitadelServerUnavailableException::class);

        $verifier->verify($this->signed($this->encrypted($token), $now));
    }

    public function testRefusesABodyThatIsNotEncrypted(): void
    {
        $now = $this->clock->now()->getTimestamp();
        $this->expectException(ZitadelWebhookInvalidException::class);

        $this->encryptingVerifier()->verify($this->signed('{"sub":"u"}', $now));
    }

    public function testRefusesAWrongDecrypter(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelWebhookVerifier(new ZitadelSecret('key'), $this->clock, new ZitadelMemoryCache(clock: $this->clock), decrypter: ZitadelPemDecrypter::fromPem(self::pem()));
    }

    #[DataProvider('encryptedBodiesProvider')]
    public function testEncryptedBody(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function encryptedBodiesProvider(): iterable
    {
        yield 'opens a signed body' => [static function (self $t): void {
            $now = $t->clock->now()->getTimestamp();
            $token = $t->issuer->sign(['sub' => 'u'], $now, 'JWT');
            $body = $t->encryptingVerifier()->verify($t->signed($t->encrypted($token), $now));
            self::assertStringContainsString('"sub":"u"', $body);
        }];
        foreach ([
            'cannot open' => static fn(self $t, string $signed): string => 'x.y.z.w.v',
            'not signed' => static fn(self $t, string $signed): string => $t->encrypted('not a token'),
            'no claims' => static fn(self $t, string $signed): string => $t->encrypted('{"user":"ada"}'),
            'bad signature' => static fn(self $t, string $signed): string => $t->encrypted(substr($signed, 0, -4) . 'AAAA'),
            'unsigned' => static fn(self $t, string $signed): string => $t->encrypted('eyJhbGciOiJFUzI1NiJ9.e30.AAAA'),
        ] as $name => $make) {
            yield 'refuses: ' . $name => [static function (self $t) use ($make): void {
                $now = $t->clock->now()->getTimestamp();
                $body = $make($t, $t->issuer->sign(['sub' => 'u'], $now, 'JWT'));
                $t->expectException(ZitadelWebhookInvalidException::class);
                $t->encryptingVerifier()->verify($t->signed($body, $now));
            }];
        }
    }

    /** @param array<string, mixed> $claims */
    #[TestWith([['exp' => 1]], 'expired')]
    #[TestWith([['nbf' => 9999999999]], 'not yet valid')]
    public function testAnEncryptedTokenWithAWrongTimeIsRefused(array $claims): void
    {
        $now = $this->clock->now()->getTimestamp();
        $token = ZitadelJwt::sign($this->issuer->signer, $claims);
        $this->expectException(ZitadelWebhookInvalidException::class);

        $this->encryptingVerifier()->verify($this->signed($this->encrypted($token), $now));
    }

    public function testWhiteSpaceAroundAnEncryptedBodyIsRefused(): void
    {
        $now = $this->clock->now()->getTimestamp();
        $token = $this->issuer->sign(['sub' => 'u'], $now, 'JWT');
        $this->expectException(ZitadelWebhookInvalidException::class);

        $this->encryptingVerifier()->verify($this->signed($this->encrypted($token) . "\n", $now));
    }

    public function testAnEmptyObjectOfAnEncryptedBodyStaysAnObject(): void
    {
        $now = $this->clock->now()->getTimestamp();
        $token = $this->issuer->sign(['a' => new \stdClass()], $now, 'JWT');

        $body = $this->encryptingVerifier()->verify($this->signed($this->encrypted($token), $now));

        self::assertStringContainsString('"a":{}', $body);
    }

    #[DataProvider('webhookVectorsProvider')]
    public function testWebhookVectors(string $name): void
    {
        foreach (self::WEBHOOK['cases'] as $case) {
            if ($case['name'] !== $name) {
                continue;
            }
            $verifier = new ZitadelWebhookVerifier(
                new ZitadelSecret(self::WEBHOOK['secret']),
                new ZitadelFixedClock(new \DateTimeImmutable('@' . self::WEBHOOK['now'])),
                new ZitadelMemoryCache(),
                toleranceSeconds: self::WEBHOOK['toleranceSeconds'],
            );
            $request = new ServerRequest('POST', 'https://app.example.com/webhook', [self::WEBHOOK['headerName'] => $case['header']], $case['body']);
            $valid = true;
            try {
                self::assertSame($case['body'], $verifier->verify($request));
            } catch (ZitadelWebhookInvalidException) {
                $valid = false;
            }

            self::assertSame($case['valid'], $valid);
        }
    }

    /** @return iterable<string, array{string}> */
    public static function webhookVectorsProvider(): iterable
    {
        foreach (self::WEBHOOK['cases'] as $case) {
            yield $case['name'] => [$case['name']];
        }
    }

    private function encryptingVerifier(): ZitadelWebhookVerifier
    {
        return new ZitadelWebhookVerifier(
            new ZitadelSecret('key'),
            $this->clock,
            new ZitadelMemoryCache(clock: $this->clock),
            decrypter: ZitadelPemDecrypter::fromPem(self::pem()),
            issuerKeys: $this->auth()->keys,
        );
    }

    private static function pem(): string
    {
        static $pem = null;
        if (!is_string($pem)) {
            $key = openssl_pkey_new(['private_key_type' => OPENSSL_KEYTYPE_RSA, 'private_key_bits' => 2048]);
            self::assertNotFalse($key);
            self::assertTrue(openssl_pkey_export($key, $pem));
        }
        self::assertIsString($pem);

        return $pem;
    }

    private function encrypted(string $plaintext): string
    {
        $b64 = static fn(string $bytes): string => rtrim(strtr(base64_encode($bytes), '+/', '-_'), '=');
        $key = openssl_pkey_get_private(self::pem());
        self::assertNotFalse($key);
        $details = openssl_pkey_get_details($key);
        self::assertIsArray($details);
        self::assertIsString($details['key']);
        $content = random_bytes(32);
        $iv = random_bytes(12);
        self::assertTrue(openssl_public_encrypt($content, $wrapped, $details['key'], OPENSSL_PKCS1_OAEP_PADDING, 'sha256'));
        self::assertIsString($wrapped);
        $header = $b64('{"alg":"RSA-OAEP-256","enc":"A256GCM"}');
        $ciphertext = openssl_encrypt($plaintext, 'aes-256-gcm', $content, OPENSSL_RAW_DATA, $iv, $tag, $header);
        self::assertNotFalse($ciphertext);

        return implode('.', [$header, $b64($wrapped), $b64($iv), $b64($ciphertext), $b64($tag)]);
    }

    private function nearMiss(string $mac): string
    {
        return 'v1=' . substr($mac, 0, -1) . (str_ends_with($mac, '0') ? '1' : '0');
    }

    /** @param \Closure(self, ZitadelWebhookVerifier, int): \Psr\Http\Message\ServerRequestInterface $make */
    private static function refusing(\Closure $make): \Closure
    {
        return static function (self $t) use ($make): void {
            $verifier = $t->verifier();
            $request = $make($t, $verifier, $t->clock->now()->getTimestamp());
            $t->expectException(ZitadelWebhookInvalidException::class);
            $verifier->verify($request);
        };
    }

    private function verifier(): ZitadelWebhookVerifier
    {
        return new ZitadelWebhookVerifier(new ZitadelSecret('key'), $this->clock, $this->cache);
    }

    private function signed(string $body, int $time, string $key = 'key'): ServerRequest
    {
        $signature = hash_hmac('sha256', $time . '.' . $body, $key);

        return new ServerRequest('POST', '/hook', ['ZITADEL-Signature' => "t={$time},v1={$signature}"], $body);
    }
}
