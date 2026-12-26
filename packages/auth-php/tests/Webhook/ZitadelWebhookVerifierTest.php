<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Webhook;

use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\Attributes\TestWith;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelWebhookInvalidException;
use Zitadel\Auth\Jose\ZitadelPemDecrypter;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Tests\AuthTestCase;
use Zitadel\Auth\Tests\Vectors;
use Zitadel\Auth\Webhook\ZitadelWebhookVerifier;

final class ZitadelWebhookVerifierTest extends AuthTestCase
{
    public function testAcceptsASignedMessageOnce(): void
    {
        $verifier = $this->verifier();
        $request = $this->signed('{"a":1}', $this->clock->now()->getTimestamp());

        self::assertSame('{"a":1}', $verifier->verify($request));
        $this->expectException(ZitadelWebhookInvalidException::class);
        $verifier->verify($request);
    }

    public function testRemembersTheSignedDataUnderTheSharedCacheKey(): void
    {
        $time = $this->clock->now()->getTimestamp();
        $this->verifier()->verify($this->signed('{}', $time));
        $b64 = static fn(string $value): string => rtrim(strtr(base64_encode(hash('sha256', $value, true)), '+/', '-_'), '=');

        self::assertNotNull($this->cache->get('zitadel:replay:webhook:' . $b64($b64($time . '.{}'))));
    }

    #[DataProvider('refused')]
    public function testRefuses(string $body, int $age, string $key): void
    {
        $request = $this->signed($body, $this->clock->now()->getTimestamp() - $age, $key);
        $this->expectException(ZitadelWebhookInvalidException::class);

        $this->verifier()->verify($request);
    }

    /** @return iterable<string, array{string, int, string}> */
    public static function refused(): iterable
    {
        yield 'other key' => ['{}', 0, 'other'];
        yield 'too old' => ['{}', 301, 'key'];
        yield 'from the future' => ['{}', -301, 'key'];
        yield 'not an object' => ['[]', 0, 'key'];
    }

    public function testOpensAnEncryptedBodyAndChecksTheTokenInside(): void
    {
        $token = $this->issuer->sign(['sub' => 'u'], $this->clock->now()->getTimestamp(), 'JWT');
        $body = $this->encryptingVerifier()->verify($this->signed($this->encrypted($token), $this->clock->now()->getTimestamp()));

        self::assertStringContainsString('"sub":"u"', $body);
    }

    #[TestWith(['not a token'])]
    #[TestWith(['eyJhbGciOiJFUzI1NiJ9.e30.AAAA'])]
    public function testRefusesAnEncryptedBodyWithoutASignedToken(string $inner): void
    {
        $request = $this->signed($this->encrypted($inner), $this->clock->now()->getTimestamp());
        $this->expectException(ZitadelWebhookInvalidException::class);

        $this->encryptingVerifier()->verify($request);
    }

    public function testRefusesADecrypterWithoutTheKeysOfTheIssuer(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelWebhookVerifier(new ZitadelSecret('key'), $this->clock, decrypter: ZitadelPemDecrypter::fromPem(self::pem()));
    }

    private function encryptingVerifier(): ZitadelWebhookVerifier
    {
        return new ZitadelWebhookVerifier(
            new ZitadelSecret('key'),
            $this->clock,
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

    private function verifier(): ZitadelWebhookVerifier
    {
        return new ZitadelWebhookVerifier(new ZitadelSecret('key'), $this->clock, $this->cache);
    }

    private function signed(string $body, int $time, string $key = 'key'): ServerRequest
    {
        $signature = hash_hmac('sha256', $time . '.' . $body, $key);

        return new ServerRequest('POST', '/hook', ['ZITADEL-Signature' => "t={$time},v1={$signature}"], $body);
    }

    public function testKnowsARepeatedMessageUnderAnotherHeader(): void
    {
        $verifier = $this->verifier();
        $request = $this->signed('{}', $this->clock->now()->getTimestamp());
        $verifier->verify($request);
        $this->expectException(ZitadelWebhookInvalidException::class);

        $verifier->verify($request->withHeader('ZITADEL-Signature', $request->getHeaderLine('ZITADEL-Signature') . ',v1=00'));
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function shared(): iterable
    {
        return Vectors::cases('webhook');
    }

    /** @param array<string, mixed> $case */
    #[DataProvider('shared')]
    public function testJudgesTheSharedVectors(array $case): void
    {
        $file = Vectors::file('webhook');
        $verifier = new ZitadelWebhookVerifier(
            new ZitadelSecret(Vectors::text($file['secret'])),
            new ZitadelFixedClock(new \DateTimeImmutable('@' . Vectors::number($file['now']))),
            toleranceSeconds: Vectors::number($file['toleranceSeconds']),
        );
        $request = new ServerRequest('POST', 'https://app.example.com/webhook', [Vectors::text($file['headerName']) => Vectors::text($case['header'])], Vectors::text($case['body']));
        $valid = true;
        try {
            self::assertSame($case['body'], $verifier->verify($request));
        } catch (ZitadelWebhookInvalidException) {
            $valid = false;
        }

        self::assertSame($case['valid'], $valid);
    }
}
