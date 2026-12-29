<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Proof;

use Nyholm\Psr7\ServerRequest;
use Nyholm\Psr7\Stream;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelProofInvalidException;
use Zitadel\Auth\Failure\ZitadelProofRepeatedException;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Internal\Binding;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Jose\ZitadelPemSigner;
use Zitadel\Auth\Jose\ZitadelPublicKey;
use Zitadel\Auth\Jose\ZitadelThumbprint;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Proof\ZitadelHttpSignatureChecker;
use Zitadel\Auth\Proof\ZitadelHttpSignatureSender;
use Zitadel\Auth\Proof\ZitadelReplayGuard;
use Zitadel\Auth\Testkit\ZitadelFixedClock;

final class SignatureTest extends TestCase
{
    private const array HTTP_SIGNATURE = [
        'cases' => [
            [
                'name' => 'get',
                'method' => 'GET',
                'url' => 'https://shop.example.com/orders?page=2',
                'headers' => [
                    'Signature' => 'sig1=:QvUL3oseRBLBrYYnqAwD2APbCQGMpZp90XRZYOejBMfitrsuGhl7pgrqpa5keYHUqffkiFYRR9ed5BwnvlfXrg==:',
                    'Signature-Input' => 'sig1=("@method" "@authority" "@path" "@query");created=1800000000;keyid="ec-1";alg="ecdsa-p256-sha256";tag="agent"',
                ],
                'valid' => true,
            ],
            [
                'name' => 'post with body',
                'method' => 'POST',
                'url' => 'https://shop.example.com/orders',
                'headers' => [
                    'Content-Digest' => 'sha-256=:AVq9f1zFei3ZS3WQ8ErYCEJzkF7jPsXOvq5iJ2qX+GI=:',
                    'Signature' => 'sig1=:QlCCO4sLh37U2ejEXHejgH7b/FjqRj+uesJlUd06znblhryM6LAsSi0dmec3du07XA/Go0E/EcUIt1vdXxFruw==:',
                    'Signature-Input' => 'sig1=("@method" "@authority" "@path" "@query" "content-digest");created=1800000000;keyid="ec-1";alg="ecdsa-p256-sha256";tag="agent"',
                ],
                'body' => '{"a":1}',
                'valid' => true,
            ],
            [
                'name' => 'other method',
                'method' => 'DELETE',
                'url' => 'https://shop.example.com/orders?page=2',
                'headers' => [
                    'Signature' => 'sig1=:QvUL3oseRBLBrYYnqAwD2APbCQGMpZp90XRZYOejBMfitrsuGhl7pgrqpa5keYHUqffkiFYRR9ed5BwnvlfXrg==:',
                    'Signature-Input' => 'sig1=("@method" "@authority" "@path" "@query");created=1800000000;keyid="ec-1";alg="ecdsa-p256-sha256";tag="agent"',
                ],
                'valid' => false,
            ],
            [
                'name' => 'other host',
                'method' => 'GET',
                'url' => 'https://evil.example.com/orders?page=2',
                'headers' => [
                    'Signature' => 'sig1=:QvUL3oseRBLBrYYnqAwD2APbCQGMpZp90XRZYOejBMfitrsuGhl7pgrqpa5keYHUqffkiFYRR9ed5BwnvlfXrg==:',
                    'Signature-Input' => 'sig1=("@method" "@authority" "@path" "@query");created=1800000000;keyid="ec-1";alg="ecdsa-p256-sha256";tag="agent"',
                ],
                'valid' => false,
            ],
            [
                'name' => 'other query',
                'method' => 'GET',
                'url' => 'https://shop.example.com/orders?page=3',
                'headers' => [
                    'Signature' => 'sig1=:QvUL3oseRBLBrYYnqAwD2APbCQGMpZp90XRZYOejBMfitrsuGhl7pgrqpa5keYHUqffkiFYRR9ed5BwnvlfXrg==:',
                    'Signature-Input' => 'sig1=("@method" "@authority" "@path" "@query");created=1800000000;keyid="ec-1";alg="ecdsa-p256-sha256";tag="agent"',
                ],
                'valid' => false,
            ],
            [
                'name' => 'changed body',
                'method' => 'POST',
                'url' => 'https://shop.example.com/orders',
                'headers' => [
                    'Content-Digest' => 'sha-256=:AVq9f1zFei3ZS3WQ8ErYCEJzkF7jPsXOvq5iJ2qX+GI=:',
                    'Signature' => 'sig1=:QlCCO4sLh37U2ejEXHejgH7b/FjqRj+uesJlUd06znblhryM6LAsSi0dmec3du07XA/Go0E/EcUIt1vdXxFruw==:',
                    'Signature-Input' => 'sig1=("@method" "@authority" "@path" "@query" "content-digest");created=1800000000;keyid="ec-1";alg="ecdsa-p256-sha256";tag="agent"',
                ],
                'body' => '{"a":2}',
                'valid' => false,
            ],
            [
                'name' => 'no signature',
                'method' => 'GET',
                'url' => 'https://shop.example.com/orders?page=2',
                'headers' => [
                    'Signature-Input' => 'sig1=("@method" "@authority" "@path" "@query");created=1800000000;keyid="ec-1";alg="ecdsa-p256-sha256";tag="agent"',
                ],
                'valid' => false,
            ],
            [
                'name' => 'expires later',
                'method' => 'GET',
                'url' => 'https://shop.example.com/orders?page=2',
                'headers' => [
                    'Signature' => 'sig1=:NIuier8NMAEIcB5g7lS0ybHpMP/p5mmURFTn3nbAcPhoBadAK9SURd8np1nyNJGCaywdRBc5asJDP44BlX8oZw==:',
                    'Signature-Input' => 'sig1=("@method" "@authority" "@path" "@query");created=1800000000;expires=1800000030;keyid="ec-2";alg="ecdsa-p256-sha256";tag="agent"',
                ],
                'valid' => true,
            ],
            [
                'name' => 'expired by its own parameter',
                'method' => 'GET',
                'url' => 'https://shop.example.com/orders?page=2',
                'headers' => [
                    'Signature' => 'sig1=:PuN6Qqhx9SY2z1F6HXxvhSOn99zH/MdtSN1dXRB3bIok+Xb7PLz89mS8Yu2fJKF4FNinowYS38IbjKrIcfTbkA==:',
                    'Signature-Input' => 'sig1=("@method" "@authority" "@path" "@query");created=1800000000;expires=1799999970;keyid="ec-2";alg="ecdsa-p256-sha256";tag="agent"',
                ],
                'valid' => false,
            ],
            [
                'name' => 'expires that is not a number',
                'method' => 'GET',
                'url' => 'https://shop.example.com/orders?page=2',
                'headers' => [
                    'Signature' => 'sig1=:shWqhSc0ukRtJShx7Tm5CKz7cBsGLvXrNcSvwW+/NkfscMj8rOw5d5aZJvOyenNiC66DuHXzjZoA9wruET/SmQ==:',
                    'Signature-Input' => 'sig1=("@method" "@authority" "@path" "@query");created=1800000000;expires=soon;keyid="ec-2";alg="ecdsa-p256-sha256";tag="agent"',
                ],
                'valid' => false,
            ],
        ],
        'jwks' => [
            'keys' => [
                [
                    'use' => 'sig',
                    'kty' => 'EC',
                    'kid' => 'ec-1',
                    'crv' => 'P-256',
                    'alg' => 'ES256',
                    'x' => 'DB39wf8werXn6Yahl3T5FmjUe6EJwF3y628cx3TqfOM',
                    'y' => 'sSIig7XdNunVc1l-ok3zhfTzWg5gr-Uvl4qnP-PBOzM',
                ],
                [
                    'use' => 'sig',
                    'kty' => 'EC',
                    'x' => '8rHJfdSBB109vCgKUOzhMbeH2cc-SOSbe7bYav5sado',
                    'y' => '5fcybzsB2qexlD8cnNO1en6lgMYWhXswgwun5dPOwBo',
                    'crv' => 'P-256',
                    'kid' => 'ec-2',
                    'alg' => 'ES256',
                ],
            ],
        ],
        'maxAgeSeconds' => 60,
        'now' => 1800000000,
    ];

    #[DataProvider('signatureCases')]
    public function testSignature(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function signatureCases(): iterable
    {
        yield 'covers the token and the body' => [static function (): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $sender = new ZitadelHttpSignatureSender($signer, 'agent-order', $clock);
            $checker = self::checker($signer, $clock);
            $claims = new ZitadelClaims([]);
            $unsigned = new ServerRequest('POST', 'https://api.test/a?a=1', [], 'data');
            $request = self::server($sender->prove($unsigned, new ZitadelAccessToken('t'), 'n'));
            $header = $request->getHeaderLine('Signature-Input');
            self::assertStringContainsString('"authorization" "content-digest");created=', $header);
            self::assertStringEndsWith(';alg="ecdsa-p256-sha256";nonce="n";tag="agent-order"', $header);
        }];
        yield 'a new nonce for each proof' => [static function (): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $sender = new ZitadelHttpSignatureSender($signer, 'agent-order', $clock);
            $checker = self::checker($signer, $clock);
            $claims = new ZitadelClaims([]);
            $unsigned = new ServerRequest('POST', 'https://api.test/a?a=1', [], 'data');
            $first = $sender->prove(new ServerRequest('GET', 'https://api.test/a'), null)->getHeaderLine('Signature-Input');
            $second = $sender->prove(new ServerRequest('GET', 'https://api.test/a'), null)->getHeaderLine('Signature-Input');
            self::assertMatchesRegularExpression('/;nonce="[A-Za-z0-9_-]{22}"/', $first);
            self::assertNotSame($first, $second);
        }];
        yield 'accepts the signed request and keeps its body' => [static function (): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $sender = new ZitadelHttpSignatureSender($signer, 'agent-order', $clock);
            $checker = self::checker($signer, $clock);
            $claims = new ZitadelClaims([]);
            $unsigned = new ServerRequest('POST', 'https://api.test/a?a=1', [], 'data');
            $request = self::server($sender->prove($unsigned, new ZitadelAccessToken('t'), 'n'));
            self::assertSame([], $checker->check($request, $claims));
            self::assertSame('data', (string) $request->getBody(), 'the body is not consumed');
        }];
        yield 'refuses a replay' => [static function (self $t): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $sender = new ZitadelHttpSignatureSender($signer, 'agent-order', $clock);
            $checker = self::checker($signer, $clock);
            $claims = new ZitadelClaims([]);
            $unsigned = new ServerRequest('POST', 'https://api.test/a?a=1', [], 'data');
            $request = self::server($sender->prove($unsigned, new ZitadelAccessToken('t'), 'n'));
            $checker->check($request, $claims);
            $t->expectException(ZitadelProofRepeatedException::class);
            $checker->check($request, $claims);
        }];
        yield 'refuses a changed method' => [static function (): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $sender = new ZitadelHttpSignatureSender($signer, 'agent-order', $clock);
            $checker = self::checker($signer, $clock);
            $claims = new ZitadelClaims([]);
            $unsigned = new ServerRequest('POST', 'https://api.test/a?a=1', [], 'data');
            $good = self::server($sender->prove($unsigned, new ZitadelAccessToken('t'), 'n'));
            self::assertRefused($checker, $good->withMethod('PUT'), $claims, 'method');
        }];
        yield 'refuses a changed host' => [static function (): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $sender = new ZitadelHttpSignatureSender($signer, 'agent-order', $clock);
            $checker = self::checker($signer, $clock);
            $claims = new ZitadelClaims([]);
            $unsigned = new ServerRequest('POST', 'https://api.test/a?a=1', [], 'data');
            $good = self::server($sender->prove($unsigned, new ZitadelAccessToken('t'), 'n'));
            self::assertRefused($checker, $good->withUri($good->getUri()->withHost('evil.example.com')), $claims, 'host');
        }];
        yield 'refuses a changed path' => [static function (): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $sender = new ZitadelHttpSignatureSender($signer, 'agent-order', $clock);
            $checker = self::checker($signer, $clock);
            $claims = new ZitadelClaims([]);
            $unsigned = new ServerRequest('POST', 'https://api.test/a?a=1', [], 'data');
            $good = self::server($sender->prove($unsigned, new ZitadelAccessToken('t'), 'n'));
            self::assertRefused($checker, $good->withUri($good->getUri()->withPath('/b')), $claims, 'path');
        }];
        yield 'refuses a changed query' => [static function (): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $sender = new ZitadelHttpSignatureSender($signer, 'agent-order', $clock);
            $checker = self::checker($signer, $clock);
            $claims = new ZitadelClaims([]);
            $unsigned = new ServerRequest('POST', 'https://api.test/a?a=1', [], 'data');
            $good = self::server($sender->prove($unsigned, new ZitadelAccessToken('t'), 'n'));
            self::assertRefused($checker, $good->withUri($good->getUri()->withQuery('a=2')), $claims, 'query');
        }];
        yield 'refuses a changed token' => [static function (): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $sender = new ZitadelHttpSignatureSender($signer, 'agent-order', $clock);
            $checker = self::checker($signer, $clock);
            $claims = new ZitadelClaims([]);
            $unsigned = new ServerRequest('POST', 'https://api.test/a?a=1', [], 'data');
            $good = self::server($sender->prove($unsigned, new ZitadelAccessToken('t'), 'n'));
            self::assertRefused($checker, $good->withHeader('Authorization', 'Bearer other'), $claims, 'token');
        }];
        yield 'refuses a changed body' => [static function (): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $sender = new ZitadelHttpSignatureSender($signer, 'agent-order', $clock);
            $checker = self::checker($signer, $clock);
            $claims = new ZitadelClaims([]);
            $unsigned = new ServerRequest('POST', 'https://api.test/a?a=1', [], 'data');
            $good = self::server($sender->prove($unsigned, new ZitadelAccessToken('t'), 'n'));
            self::assertRefused($checker, $good->withBody(Stream::create('else')), $claims, 'body');
        }];
        yield 'refuses a changed digest' => [static function (): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $sender = new ZitadelHttpSignatureSender($signer, 'agent-order', $clock);
            $checker = self::checker($signer, $clock);
            $claims = new ZitadelClaims([]);
            $unsigned = new ServerRequest('POST', 'https://api.test/a?a=1', [], 'data');
            $good = self::server($sender->prove($unsigned, new ZitadelAccessToken('t'), 'n'));
            self::assertRefused($checker, $good->withoutHeader('Content-Digest'), $claims, 'digest');
        }];
        yield 'refuses a changed signature' => [static function (): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $sender = new ZitadelHttpSignatureSender($signer, 'agent-order', $clock);
            $checker = self::checker($signer, $clock);
            $claims = new ZitadelClaims([]);
            $unsigned = new ServerRequest('POST', 'https://api.test/a?a=1', [], 'data');
            $good = self::server($sender->prove($unsigned, new ZitadelAccessToken('t'), 'n'));
            self::assertRefused($checker, $good->withoutHeader('Signature'), $claims, 'signature');
        }];
        yield 'refuses a changed unsigned' => [static function (): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $sender = new ZitadelHttpSignatureSender($signer, 'agent-order', $clock);
            $checker = self::checker($signer, $clock);
            $claims = new ZitadelClaims([]);
            $unsigned = new ServerRequest('POST', 'https://api.test/a?a=1', [], 'data');
            self::assertRefused($checker, new ServerRequest('GET', 'https://api.test/'), $claims, 'unsigned');
        }];
        foreach ([
            'a name twice in one case' => [['x-a', 'x-a'], 1],
            'a repeated name' => [['x-a', 'X-A'], 1],
            'more than 32 names' => [array_map(static fn(int $i): string => 'x-' . $i, range(1, 29)), 1],
            'more than 64 KiB of data' => [['x-a'], 70_000],
        ] as $name => [$names, $length]) {
            yield 'refuses ' . $name => [static function () use ($names, $length): void {
                $clock = new ZitadelFixedClock();
                $signer = self::signer();
                $request = self::covering($signer, $clock, $names, str_repeat('v', $length));
                self::assertRefused(self::checker($signer, $clock), $request, new ZitadelClaims([]), 'covered');
            }];
        }
        yield 'accepts 32 names' => [static function (): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $request = self::covering($signer, $clock, array_map(static fn(int $i): string => 'x-' . $i, range(1, 28)), 'v');
            self::assertSame([], self::checker($signer, $clock)->check($request, new ZitadelClaims([])));
        }];
        yield 'signs the public address without a default port' => [static function (): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $sender = new ZitadelHttpSignatureSender($signer, 'agent-order', $clock);
            $sent = $sender->prove(new ServerRequest('GET', 'https://api.test/a', ['Host' => 'api.test:443']), null);
            self::assertSame('api.test', $sent->getHeaderLine('Host'));
            // A server behind a proxy sees another host than the client signed.
            $received = $sent->withUri($sent->getUri()->withHost('internal'))->withHeader('Host', 'internal:8080');
            $public = Binding::public(self::server($received), new ZitadelResourceUrl('https://api.test:443/a'));
            self::assertSame('api.test', $public->getHeaderLine('Host'));
            self::assertSame([], self::checker($signer, $clock)->check($public, new ZitadelClaims([])));
        }];
        yield 'refuses a body that was added to a signed request' => [static function (): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $sender = new ZitadelHttpSignatureSender($signer, 'agent-order', $clock);
            $signed = self::server($sender->prove(new ServerRequest('POST', 'https://api.test/a'), null));
            $added = new ServerRequest('POST', (string) $signed->getUri(), $signed->getHeaders(), 'x');

            self::assertRefused(self::checker($signer, $clock), $added, new ZitadelClaims([]), 'added body');
        }];
        yield 'refuses a body over 1 MiB' => [static function (): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $sender = new ZitadelHttpSignatureSender($signer, 'agent-order', $clock);
            $signed = $sender->prove(new ServerRequest('POST', 'https://api.test/a', [], str_repeat('x', (1 << 20) + 1)), new ZitadelAccessToken('t'), 'n');

            self::assertRefused(self::checker($signer, $clock), self::server($signed), new ZitadelClaims([]), 'large body');
        }];
        yield 'needs a key' => [static function (self $t): void {
            $t->expectException(ZitadelConfigInvalidException::class);
            new ZitadelHttpSignatureChecker([], new ZitadelFixedClock(), new ZitadelReplayGuard(new ZitadelMemoryCache()));
        }];
        yield 'does not sign more than 64 KiB' => [static function (self $t): void {
            $sender = new ZitadelHttpSignatureSender(self::signer(), 'agent-order', new ZitadelFixedClock());
            $t->expectException(ZitadelProofInvalidException::class);
            $sender->prove(new ServerRequest('GET', 'https://api.test/' . str_repeat('a', 65_536)), null);
        }];
        foreach ([
            'a fraction of the time' => static fn(int $at): string => $at . '.0',
            'an exponent of the time' => static fn(int $at): string => $at . 'e0',
            'a sign of the time' => static fn(int $at): string => '+' . $at,
            'a hex time' => static fn(int $at): string => '0x' . dechex($at),
        ] as $name => $format) {
            yield 'refuses ' . $name => [static function () use ($format): void {
                $clock = new ZitadelFixedClock();
                $signer = self::signer();
                $request = self::covering($signer, $clock, [], '', '', $format($clock->now()->getTimestamp()));

                self::assertRefused(self::checker($signer, $clock), $request, new ZitadelClaims([]), 'created');
            }];
        }
        yield 'refuses a quoted time of creation' => [static function (): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $request = self::covering($signer, $clock, [], '', '"');

            self::assertRefused(self::checker($signer, $clock), $request, new ZitadelClaims([]), 'quoted created');
        }];
        yield 'refuses an old proof' => [static function (): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $sender = new ZitadelHttpSignatureSender($signer, 'agent-order', $clock);
            $checker = self::checker($signer, $clock);
            $claims = new ZitadelClaims([]);
            $unsigned = new ServerRequest('POST', 'https://api.test/a?a=1', [], 'data');
            $request = self::server($sender->prove($unsigned, new ZitadelAccessToken('t'), 'n'));
            $clock->advance(120);
            self::assertRefused($checker, $request, $claims, 'old');
        }];
    }

    #[DataProvider('signatureVectors')]
    public function testSignatureVectors(string $name): void
    {
        foreach (self::HTTP_SIGNATURE['cases'] as $case) {
            if ($case['name'] !== $name) {
                continue;
            }
            $keys = array_map(
                ZitadelPublicKey::fromJwk(...),
                self::HTTP_SIGNATURE['jwks']['keys'],
            );
            $checker = new ZitadelHttpSignatureChecker($keys, new ZitadelFixedClock(self::HTTP_SIGNATURE['now']), new ZitadelReplayGuard(new ZitadelMemoryCache()), new \DateInterval('PT' . self::HTTP_SIGNATURE['maxAgeSeconds'] . 'S'));
            $request = new ServerRequest($case['method'], $case['url'], $case['headers'], $case['body'] ?? '');
            $valid = true;
            try {
                $checker->check($request, new ZitadelClaims([]));
            } catch (ZitadelProofInvalidException) {
                $valid = false;
            }

            self::assertSame($case['valid'], $valid);
        }
    }

    /** @return iterable<string, array{string}> */
    public static function signatureVectors(): iterable
    {
        foreach (self::HTTP_SIGNATURE['cases'] as $case) {
            yield $case['name'] => [$case['name']];
        }
    }

    /** An ECDSA signature has a second valid form, so the replay key is the signed data. */
    public function testRefusesAUsedRequestThatHasTheSecondFormOfItsSignature(): void
    {
        $clock = new ZitadelFixedClock();
        $signer = self::signer();
        $checker = self::checker($signer, $clock);
        $request = self::server(new ZitadelHttpSignatureSender($signer, '', $clock)
            ->prove(new ServerRequest('GET', 'https://api.test/orders'), new ZitadelAccessToken('t')));
        $checker->check($request, new ZitadelClaims([]));

        $value = $request->getHeaderLine('Signature');
        self::assertStringStartsWith('sig1=:', $value);
        $raw = (string) base64_decode(substr($value, 6, -1), true);
        self::assertSame(64, strlen($raw));
        // The order of the P-256 group; the other form of (r, s) is (r, n - s).
        $order = (string) hex2bin('ffffffff00000000ffffffffffffffffbce6faada7179e84f3b9cac2fc632551');
        $other = '';
        $borrow = 0;
        for ($i = 31; $i >= 0; $i--) {
            $digit = ord($order[$i]) - ord($raw[32 + $i]) - $borrow;
            $borrow = $digit < 0 ? 1 : 0;
            $other = chr(($digit + 256) % 256) . $other;
        }
        $changed = $request->withHeader('Signature', 'sig1=:' . base64_encode(substr($raw, 0, 32) . $other) . ':');

        $this->expectException(ZitadelProofRepeatedException::class);
        $checker->check($changed, new ZitadelClaims([]));
    }

    #[DataProvider('replayProtectionIsOnByDefaultCases')]
    public function testReplayProtectionIsOnByDefault(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function replayProtectionIsOnByDefaultCases(): iterable
    {
        yield 'no checker without a guard' => [static function (): void {
            $parameter = new \ReflectionMethod(ZitadelHttpSignatureChecker::class, '__construct')->getParameters()[2];
            self::assertSame('replayGuard', $parameter->getName());
            self::assertFalse($parameter->isOptional());
            self::assertFalse($parameter->allowsNull());
        }];
        yield 'a second use is refused' => [static function (self $t): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $sender = new ZitadelHttpSignatureSender($signer, '', $clock);
            $checker = self::checker($signer, $clock);
            $sign = static fn(): ServerRequest => self::server($sender->prove(new ServerRequest('GET', 'https://api.test/orders'), null));
            $first = $sign();
            $checker->check($first, new ZitadelClaims([]));
            $t->expectException(ZitadelProofRepeatedException::class);
            $checker->check($first, new ZitadelClaims([]));
        }];
        yield 'two requests of one second are two proofs' => [static function (): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $sender = new ZitadelHttpSignatureSender($signer, '', $clock);
            $checker = self::checker($signer, $clock);
            $sign = static fn(): ServerRequest => self::server($sender->prove(new ServerRequest('GET', 'https://api.test/orders'), null));
            $checker->check($sign(), new ZitadelClaims([]));
            self::assertSame([], $checker->check($sign(), new ZitadelClaims([])));
        }];
    }

    #[DataProvider('bindings')]
    public function testAcceptsABoundTokenOnlyFromTheKeyThatItIsBoundTo(string $binding, bool $accepted): void
    {
        $clock = new ZitadelFixedClock();
        $signer = self::signer();
        $sender = new ZitadelHttpSignatureSender($signer, '', $clock);
        $checker = self::checker($signer, $clock);
        self::assertTrue($checker->bindsKey());
        $cnf = match ($binding) {
            'own' => ['jkt' => ZitadelThumbprint::of($signer->publicKey())],
            'other' => ['jkt' => 'other'],
            'certificate' => ['x5t#S256' => 'abc'],
            default => [],
        };
        $request = self::server($sender->prove(new ServerRequest('GET', 'https://api.test/orders'), null));
        $ok = true;
        try {
            $checker->check($request, new ZitadelClaims(['cnf' => $cnf]));
        } catch (ZitadelProofInvalidException) {
            $ok = false;
        }

        self::assertSame($accepted, $ok);
    }

    /** @return iterable<string, array{string, bool}> */
    public static function bindings(): iterable
    {
        yield 'own key' => ['own', true];
        yield 'other key' => ['other', false];
        yield 'other way' => ['certificate', false];
        yield 'empty' => ['empty', false];
    }

    /** A signature of a sender whose clock is ahead stays fresh for twice the age. */
    public function testAReplayAtTheLastMomentIsRefused(): void
    {
        $clock = new ZitadelFixedClock();
        $ahead = new ZitadelFixedClock($clock->now()->add(new \DateInterval('PT60S')));
        $signer = self::signer();
        $checker = self::checker($signer, $clock);
        $signed = self::server(new ZitadelHttpSignatureSender($signer, '', $ahead)
            ->prove(new ServerRequest('GET', 'https://api.test/'), null));
        $checker->check($signed, new ZitadelClaims([]));
        $clock->advance(120);
        $this->expectException(ZitadelProofRepeatedException::class);

        $checker->check($signed, new ZitadelClaims([]));
    }

    #[DataProvider('anEmptyBodyHasADigestCases')]
    public function testAnEmptyBodyHasADigest(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function anEmptyBodyHasADigestCases(): iterable
    {
        yield 'an empty POST is signed' => [static function (self $t): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $sender = new ZitadelHttpSignatureSender($signer, '', $clock);
            $checker = self::checker($signer, $clock);
            $claims = new ZitadelClaims([]);
            $signed = static fn(string $method, string $body = '', string $type = ''): ServerRequest => self::server($sender->prove(
                new ServerRequest($method, 'https://api.test/orders', $type === '' ? [] : ['Content-Type' => $type], $body),
                null,
            ));
            $request = $signed('POST');
            self::assertNotSame('', $request->getHeaderLine('Content-Digest'));
            self::assertStringContainsString('"content-digest"', $request->getHeaderLine('Signature-Input'));
            self::assertSame([], $checker->check($request, $claims));
        }];
        yield 'an empty POST without its digest' => [static function (self $t): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $sender = new ZitadelHttpSignatureSender($signer, '', $clock);
            $checker = self::checker($signer, $clock);
            $claims = new ZitadelClaims([]);
            $signed = static fn(string $method, string $body = '', string $type = ''): ServerRequest => self::server($sender->prove(
                new ServerRequest($method, 'https://api.test/orders', $type === '' ? [] : ['Content-Type' => $type], $body),
                null,
            ));
            self::assertRefused($checker, $signed('POST')->withoutHeader('Content-Digest'), $claims, 'POST');
        }];
        yield 'an empty PUT is signed' => [static function (self $t): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $sender = new ZitadelHttpSignatureSender($signer, '', $clock);
            $checker = self::checker($signer, $clock);
            $claims = new ZitadelClaims([]);
            $signed = static fn(string $method, string $body = '', string $type = ''): ServerRequest => self::server($sender->prove(
                new ServerRequest($method, 'https://api.test/orders', $type === '' ? [] : ['Content-Type' => $type], $body),
                null,
            ));
            $request = $signed('PUT');
            self::assertNotSame('', $request->getHeaderLine('Content-Digest'));
            self::assertStringContainsString('"content-digest"', $request->getHeaderLine('Signature-Input'));
            self::assertSame([], $checker->check($request, $claims));
        }];
        yield 'an empty PUT without its digest' => [static function (self $t): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $sender = new ZitadelHttpSignatureSender($signer, '', $clock);
            $checker = self::checker($signer, $clock);
            $claims = new ZitadelClaims([]);
            $signed = static fn(string $method, string $body = '', string $type = ''): ServerRequest => self::server($sender->prove(
                new ServerRequest($method, 'https://api.test/orders', $type === '' ? [] : ['Content-Type' => $type], $body),
                null,
            ));
            self::assertRefused($checker, $signed('PUT')->withoutHeader('Content-Digest'), $claims, 'PUT');
        }];
        yield 'an empty PATCH is signed' => [static function (self $t): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $sender = new ZitadelHttpSignatureSender($signer, '', $clock);
            $checker = self::checker($signer, $clock);
            $claims = new ZitadelClaims([]);
            $signed = static fn(string $method, string $body = '', string $type = ''): ServerRequest => self::server($sender->prove(
                new ServerRequest($method, 'https://api.test/orders', $type === '' ? [] : ['Content-Type' => $type], $body),
                null,
            ));
            $request = $signed('PATCH');
            self::assertNotSame('', $request->getHeaderLine('Content-Digest'));
            self::assertStringContainsString('"content-digest"', $request->getHeaderLine('Signature-Input'));
            self::assertSame([], $checker->check($request, $claims));
        }];
        yield 'an empty PATCH without its digest' => [static function (self $t): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $sender = new ZitadelHttpSignatureSender($signer, '', $clock);
            $checker = self::checker($signer, $clock);
            $claims = new ZitadelClaims([]);
            $signed = static fn(string $method, string $body = '', string $type = ''): ServerRequest => self::server($sender->prove(
                new ServerRequest($method, 'https://api.test/orders', $type === '' ? [] : ['Content-Type' => $type], $body),
                null,
            ));
            self::assertRefused($checker, $signed('PATCH')->withoutHeader('Content-Digest'), $claims, 'PATCH');
        }];
        yield 'a digest that was not signed' => [static function (self $t): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $sender = new ZitadelHttpSignatureSender($signer, '', $clock);
            $checker = self::checker($signer, $clock);
            $claims = new ZitadelClaims([]);
            $signed = static fn(string $method, string $body = '', string $type = ''): ServerRequest => self::server($sender->prove(
                new ServerRequest($method, 'https://api.test/orders', $type === '' ? [] : ['Content-Type' => $type], $body),
                null,
            ));
            self::assertRefused($checker, $signed('GET')->withHeader('Content-Digest', 'sha-256=:AAAA:'), $claims, 'a digest that was not signed');
        }];
        yield 'a signed body taken away' => [static function (self $t): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $sender = new ZitadelHttpSignatureSender($signer, '', $clock);
            $checker = self::checker($signer, $clock);
            $claims = new ZitadelClaims([]);
            $signed = static fn(string $method, string $body = '', string $type = ''): ServerRequest => self::server($sender->prove(
                new ServerRequest($method, 'https://api.test/orders', $type === '' ? [] : ['Content-Type' => $type], $body),
                null,
            ));
            self::assertRefused($checker, $signed('DELETE', '{"a":1}')->withBody(Stream::create('')), $claims, 'a signed body taken away');
        }];
        yield 'multipart' => [static function (self $t): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $sender = new ZitadelHttpSignatureSender($signer, '', $clock);
            $checker = self::checker($signer, $clock);
            $claims = new ZitadelClaims([]);
            $signed = static fn(string $method, string $body = '', string $type = ''): ServerRequest => self::server($sender->prove(
                new ServerRequest($method, 'https://api.test/orders', $type === '' ? [] : ['Content-Type' => $type], $body),
                null,
            ));
            self::assertRefused($checker, $signed('POST', '--x--', 'multipart/form-data; boundary=x'), $claims, 'multipart');
        }];
        yield 'multipart in capitals' => [static function (self $t): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $sender = new ZitadelHttpSignatureSender($signer, '', $clock);
            $checker = self::checker($signer, $clock);
            $claims = new ZitadelClaims([]);
            $signed = static fn(string $method, string $body = '', string $type = ''): ServerRequest => self::server($sender->prove(
                new ServerRequest($method, 'https://api.test/orders', $type === '' ? [] : ['Content-Type' => $type], $body),
                null,
            ));
            self::assertRefused($checker, $signed('POST', '--x--', ' Multipart/Mixed; boundary=x'), $claims, 'multipart in capitals');
        }];
        yield 'a POST without a digest' => [static function (self $t): void {
            $clock = new ZitadelFixedClock();
            $signer = self::signer();
            $sender = new ZitadelHttpSignatureSender($signer, '', $clock);
            $checker = self::checker($signer, $clock);
            $claims = new ZitadelClaims([]);
            $signed = static fn(string $method, string $body = '', string $type = ''): ServerRequest => self::server($sender->prove(
                new ServerRequest($method, 'https://api.test/orders', $type === '' ? [] : ['Content-Type' => $type], $body),
                null,
            ));
            self::assertRefused($checker, $signed('GET')->withMethod('POST'), $claims, 'a POST without a digest');
        }];
    }

    private static function assertRefused(ZitadelHttpSignatureChecker $checker, ServerRequest $request, ZitadelClaims $claims, string $name): void
    {
        try {
            $checker->check($request, $claims);
            self::fail('Accepted: ' . $name);
        } catch (ZitadelProofInvalidException) {
        }
    }

    private static function server(\Psr\Http\Message\RequestInterface $request): ServerRequest
    {
        self::assertInstanceOf(ServerRequest::class, $request);

        return $request;
    }

    private static function checker(ZitadelPemSigner $signer, ZitadelFixedClock $clock): ZitadelHttpSignatureChecker
    {
        return new ZitadelHttpSignatureChecker([$signer->publicKey()], $clock, new ZitadelReplayGuard(new ZitadelMemoryCache(clock: $clock)));
    }

    private static function signer(): ZitadelPemSigner
    {
        $key = openssl_pkey_new(['private_key_type' => OPENSSL_KEYTYPE_EC, 'curve_name' => 'prime256v1']);
        self::assertNotFalse($key);
        openssl_pkey_export($key, $pem);
        self::assertIsString($pem);

        return new ZitadelPemSigner(new ZitadelSecret($pem), 'ES256');
    }

    /**
     * A GET request that is signed over the usual names and further headers, so that only the
     * list of names can make a checker refuse it.
     *
     * @param list<string> $names
     */
    private static function covering(ZitadelPemSigner $signer, ZitadelFixedClock $clock, array $names, string $value, string $quote = '', ?string $created = null): ServerRequest
    {
        $request = new ServerRequest('GET', 'https://api.test/a');
        foreach ($names as $name) {
            $request = $request->withHeader($name, $value);
        }
        $all = ['@method', '@authority', '@path', '@query', ...$names];
        $parameters = '("' . implode('" "', $all) . '");created=' . $quote . ($created ?? (string) $clock->now()->getTimestamp()) . $quote;
        // Built by hand, because the library builds no data that is too long.
        $base = '';
        foreach ($all as $name) {
            $base .= '"' . $name . '": ' . match ($name) {
                '@method' => 'GET',
                '@authority' => 'api.test',
                '@path' => '/a',
                '@query' => '?',
                default => $request->getHeaderLine($name),
            } . "\n";
        }

        return $request
            ->withHeader('Signature-Input', 'sig1=' . $parameters)
            ->withHeader('Signature', 'sig1=:' . base64_encode($signer->sign($base . '"@signature-params": ' . $parameters)) . ':');
    }

}
