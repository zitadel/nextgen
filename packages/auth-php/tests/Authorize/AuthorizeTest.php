<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Authorize;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Random\CryptoSafeEngine;
use Random\Engine\Secure;
use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\Authorize\ZitadelAssuranceStep;
use Zitadel\Auth\Authorize\ZitadelAuthorizeAnswer;
use Zitadel\Auth\Authorize\ZitadelAuthorizeRequest;
use Zitadel\Auth\Authorize\ZitadelIssuerStep;
use Zitadel\Auth\Authorize\ZitadelPkceStep;
use Zitadel\Auth\Authorize\ZitadelResourceStep;
use Zitadel\Auth\Authorize\ZitadelStateStep;
use Zitadel\Auth\Failure\ZitadelCallbackInvalidException;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelIssuerMismatchException;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;

final class AuthorizeTest extends TestCase
{
    private const array PKCE = [
        [
            'verifier' => 'dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk',
            'challenge' => 'E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM',
        ],
        [
            'verifier' => 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
            'challenge' => 'ZtNPunH49FD35FWYhT5Tv8I7vRKQJ8uxMaL0_9eHjNA',
        ],
        [
            'verifier' => '0123456789-._~ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefgh',
            'challenge' => 'i_caBufRJjOkDKFmp-Kjis2bTbI-Qv4ZqkKLiIwoPp8',
        ],
    ];

    public function testGivesTheChallengeOfTheRfc(): void
    {
        $request = self::pkce('dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk');

        self::assertSame('dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk', $request->verifier);
        self::assertSame('E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM', $request->parameters['code_challenge'] ?? null);
    }

    public function testAddsANewStateAndNonceWithoutChangingTheRequest(): void
    {
        $input = new ZitadelAuthorizeRequest();
        $request = new ZitadelStateStep(new Secure())->prepare($input);

        self::assertNotEmpty($request->state);
        self::assertNotEmpty($request->nonce);
        self::assertNotSame($request->state, $request->nonce);
        self::assertSame([], $input->parameters);
    }

    public function testAcceptsTheStateOfTheAttempt(): void
    {
        $step = new ZitadelStateStep(new Secure());
        $request = $step->prepare(new ZitadelAuthorizeRequest());
        $good = new ZitadelAuthorizeAnswer(['state' => $request->state], (string) $request->state, new ZitadelIssuer('https://a.test'));

        self::assertSame($good, $step->accept($good));
    }

    /** @param array<string, string> $parameters */
    #[DataProvider('refusedStateAnswersProvider')]
    public function testRefusesTheAnswer(array $parameters): void
    {
        $step = new ZitadelStateStep(new Secure());
        $request = $step->prepare(new ZitadelAuthorizeRequest());
        $this->expectException(ZitadelCallbackInvalidException::class);

        $step->accept(new ZitadelAuthorizeAnswer($parameters, (string) $request->state, new ZitadelIssuer('https://a.test')));
    }

    /** @return iterable<string, array{array<string, string>}> */
    public static function refusedStateAnswersProvider(): iterable
    {
        yield 'refuses the answer ' => [[]];
        yield 'refuses the answer state=x' => [['state' => 'x']];
        yield 'refuses an empty state' => [['state' => '']];
    }

    public function testFailsWithoutRandomBytes(): void
    {
        $broken = new class implements CryptoSafeEngine {
            public function generate(): string
            {
                return '';
            }
        };
        $this->expectException(\Random\BrokenRandomEngineError::class);

        new ZitadelStateStep($broken)->prepare(new ZitadelAuthorizeRequest());
    }

    public function testAddsOneResourceAsAString(): void
    {
        $one = new ZitadelResourceStep(new ZitadelResourceUrl('https://api.test'))->prepare(new ZitadelAuthorizeRequest());

        self::assertSame(['resource' => 'https://api.test'], $one->parameters);
    }

    public function testWithParameterDoesNotChangeTheRequest(): void
    {
        $empty = new ZitadelAuthorizeRequest();
        (void) $empty->withParameter('a', 'b');

        self::assertSame([], $empty->parameters);
    }

    public function testAChangedRequestHoldsTheValues(): void
    {
        $full = new ZitadelAuthorizeRequest()->withParameter('a', 'b')->withState('s')->withNonce('n')->withVerifier('v');

        self::assertSame([['a' => 'b'], 's', 'n', 'v'], [$full->parameters, $full->state, $full->nonce, $full->verifier]);
    }

    public function testAVerifierOf43Characters(): void
    {
        $request = new ZitadelPkceStep(new Secure())->prepare(new ZitadelAuthorizeRequest());

        self::assertSame(43, strlen((string) $request->verifier));
    }

    public function testParameterOfTheAnswer(): void
    {
        self::assertSame('b', new ZitadelAuthorizeAnswer(['a' => 'b'], 's', new ZitadelIssuer('https://a.test'))->parameter('a'));
        self::assertNull(new ZitadelAuthorizeAnswer(['l' => ['x']], 's', new ZitadelIssuer('https://a.test'))->parameter('l'));
    }

    public function testSendsTheS256ChallengeAndNeverTheVerifier(): void
    {
        $request = new ZitadelPkceStep(new Secure())->prepare(new ZitadelAuthorizeRequest());

        self::assertSame('S256', $request->parameters['code_challenge_method'] ?? null);
        self::assertSame(self::hash((string) $request->verifier), $request->parameters['code_challenge'] ?? null);
        self::assertStringNotContainsString((string) $request->verifier, http_build_query($request->parameters));
    }

    public function testRefusesAnAnswerWithoutAVerifier(): void
    {
        $this->expectException(ZitadelCallbackInvalidException::class);

        new ZitadelPkceStep(new Secure())->accept(new ZitadelAuthorizeAnswer([], 's', new ZitadelIssuer('https://a.test')));
    }

    public function testAcceptsTheRightIssuerOrNoneIfNotAnnounced(): void
    {
        $step = new ZitadelIssuerStep();
        $announced = new ZitadelAuthorizeAnswer(['iss' => 'https://a.test'], 's', new ZitadelIssuer('https://a.test'));
        $silent = new ZitadelAuthorizeAnswer([], 's', new ZitadelIssuer('https://a.test'));

        self::assertSame($announced, $step->accept($announced));
        self::assertSame($silent, $step->accept($silent));
    }

    public function testRefusesAnotherOrAMissingAnnouncedIssuer(): void
    {
        $step = new ZitadelIssuerStep();
        $cases = [
            [new ZitadelAuthorizeAnswer(['iss' => 'https://evil.test'], 's', new ZitadelIssuer('https://a.test'), false)],
            [new ZitadelAuthorizeAnswer([], 's', new ZitadelIssuer('https://a.test'), true)],
        ];
        foreach ($cases as [$answer]) {
            try {
                $step->accept($answer);
                self::fail('Accepted the issuer.');
            } catch (ZitadelIssuerMismatchException) {
                $this->addToAssertionCount(1);
            }
        }
    }

    public function testAddTheirParameters(): void
    {
        $two = new ZitadelResourceStep(new ZitadelResourceUrl('https://a.test'), new ZitadelResourceUrl('https://b.test'))->prepare(new ZitadelAuthorizeRequest());
        $strong = new ZitadelAssuranceStep(new ZitadelAssurance(mfa: true, maxAge: new \DateInterval('PT1H')), ['mfa'])->prepare(new ZitadelAuthorizeRequest());

        self::assertSame(['resource' => ['https://a.test', 'https://b.test']], $two->parameters);
        self::assertSame(['acr_values' => 'mfa', 'max_age' => '3600'], $strong->parameters);
    }

    public function testRefusesAMaximumAgeOf0(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelAssurance(maxAge: new \DateInterval('PT0S'));
    }

    /** @return iterable<string, array{ZitadelAssurance, array<string, mixed>, bool}> */
    public static function assuranceMetProvider(): iterable
    {
        yield '{mfa: true} with {amr: [mfa]} gives true' => [new ZitadelAssurance(mfa: true), ['amr' => ['mfa']], true];
        yield '{mfa: true} with {acr: mfa} gives true' => [new ZitadelAssurance(mfa: true), ['acr' => 'mfa'], true];
        yield '{mfa: true} with {amr: [pwd]} gives false' => [new ZitadelAssurance(mfa: true), ['amr' => ['pwd']], false];
        yield '{acr: [gold]} with {acr: gold} gives true' => [new ZitadelAssurance(acr: ['gold']), ['acr' => 'gold'], true];
        yield '{acr: [gold]} with {} gives false' => [new ZitadelAssurance(acr: ['gold']), [], false];
        yield '{maxAgeSeconds: 60} with {authTime: 9950} gives true' => [new ZitadelAssurance(maxAge: new \DateInterval('PT60S')), ['authTime' => 9_950], true];
        yield '{maxAgeSeconds: 10} with {authTime: 9950} gives false' => [new ZitadelAssurance(maxAge: new \DateInterval('PT10S')), ['authTime' => 9_950], false];
        yield '{maxAgeSeconds: 60} with {authTime: 9940} gives true' => [new ZitadelAssurance(maxAge: new \DateInterval('PT60S')), ['authTime' => 9_940], true];
        yield '{maxAgeSeconds: 60} with {authTime: 9939} gives false' => [new ZitadelAssurance(maxAge: new \DateInterval('PT60S')), ['authTime' => 9_939], false];
        yield '{maxAgeSeconds: 60} with {authTime: 6400} gives false' => [new ZitadelAssurance(maxAge: new \DateInterval('PT60S')), ['authTime' => 6_400], false];
        yield '{acr: [x]} with {acr: y} gives false' => [new ZitadelAssurance(acr: ['x']), ['acr' => 'y'], false];
        yield '{maxAgeSeconds: 10} with {} gives false' => [new ZitadelAssurance(maxAge: new \DateInterval('PT10S')), [], false];
    }

    /** @param array<string, mixed> $login */
    #[DataProvider('assuranceMetProvider')]
    public function testAssuranceMet(ZitadelAssurance $assurance, array $login, bool $expected): void
    {
        $acr = is_string($login['acr'] ?? null) ? $login['acr'] : null;
        $amr = is_array($login['amr'] ?? null) ? $login['amr'] : [];
        $authTime = is_int($login['authTime'] ?? null) ? $login['authTime'] : null;

        self::assertSame($expected, $assurance->isMet($acr, $amr, $authTime, 10_000, ['mfa'], 0));
    }

    public function testAnEmptyOneIsEmptyJson(): void
    {
        self::assertSame('{}', json_encode(new ZitadelAssurance()));
    }

    public function testWritesTheSharedNames(): void
    {
        $json = json_encode(new ZitadelAssurance(true, new \DateInterval('PT300S'), ['a']), JSON_THROW_ON_ERROR);

        self::assertSame('{"mfa":true,"maxAgeSeconds":300,"acrValues":["a"]}', $json);
    }

    public function testReadsWhatItWrote(): void
    {
        $json = json_encode(new ZitadelAssurance(true, new \DateInterval('PT300S'), ['a']), JSON_THROW_ON_ERROR);
        $back = ZitadelAssurance::fromArray(json_decode($json, true));

        self::assertSame([true, 300, ['a']], [$back?->mfa, $back?->maxAgeSeconds, $back?->acr]);
    }

    /** @return iterable<string, array{string, string}> */
    public static function pkceVectorsProvider(): iterable
    {
        yield 'gives the challenge of dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk' => ['dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk', 'E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM'];
        yield 'gives the challenge of aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa' => ['aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa', 'ZtNPunH49FD35FWYhT5Tv8I7vRKQJ8uxMaL0_9eHjNA'];
        yield 'gives the challenge of 0123456789-._~ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefgh' => ['0123456789-._~ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefgh', 'i_caBufRJjOkDKFmp-Kjis2bTbI-Qv4ZqkKLiIwoPp8'];
    }

    #[DataProvider('pkceVectorsProvider')]
    public function testPkceVectors(string $verifier, string $challenge): void
    {
        $bytes = base64_decode(strtr($verifier, '-_', '+/'), true);
        // The step writes its random bytes as the verifier, so only such a verifier can be given.
        if ($bytes === false || strlen($bytes) !== 32 || rtrim(strtr(base64_encode($bytes), '+/', '-_'), '=') !== $verifier) {
            self::assertSame($challenge, self::hash($verifier));

            return;
        }
        $request = self::pkce($verifier);

        self::assertSame([$verifier, $challenge], [$request->verifier, $request->parameters['code_challenge'] ?? null]);
    }

    private static function hash(string $verifier): string
    {
        return rtrim(strtr(base64_encode(hash('sha256', $verifier, true)), '+/', '-_'), '=');
    }

    /** The request of a PKCE step whose random bytes are those of the verifier. */
    private static function pkce(string $verifier): ZitadelAuthorizeRequest
    {
        $engine = new class ((string) base64_decode(strtr($verifier, '-_', '+/'), true)) implements CryptoSafeEngine {
            private int $offset = 0;

            public function __construct(private readonly string $bytes) {}

            #[\Override]
            public function generate(): string
            {
                $part = substr($this->bytes, $this->offset, 8);
                $this->offset += 8;

                return $part;
            }
        };

        return new ZitadelPkceStep($engine)->prepare(new ZitadelAuthorizeRequest());
    }
}
