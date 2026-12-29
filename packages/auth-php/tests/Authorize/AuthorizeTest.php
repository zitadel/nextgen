<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Authorize;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\Attributes\TestWith;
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

    public function testPkceVectorOfRfc7636(): void
    {
        $request = self::pkce('dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk');

        self::assertSame('E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM', $request->parameters['code_challenge'] ?? null);
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('stateCases')]
    public function testStateStep(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function stateCases(): iterable
    {
        yield 'a state' => [static function (self $t): void {
            $step = new ZitadelStateStep(new Secure());
            $request = $step->prepare(new ZitadelAuthorizeRequest());
            self::assertNotEmpty($request->state);
        }];
        yield 'a nonce' => [static function (self $t): void {
            $step = new ZitadelStateStep(new Secure());
            $request = $step->prepare(new ZitadelAuthorizeRequest());
            self::assertNotEmpty($request->nonce);
        }];
        yield 'the nonce is not the state' => [static function (self $t): void {
            $step = new ZitadelStateStep(new Secure());
            $request = $step->prepare(new ZitadelAuthorizeRequest());
            self::assertNotSame($request->state, $request->nonce);
        }];
        yield 'prepare does not change the request' => [static function (self $t): void {
            $request = new ZitadelAuthorizeRequest();
            new ZitadelStateStep(new Secure())->prepare($request);
            self::assertSame([], $request->parameters);
        }];
        yield 'accepts its state' => [static function (self $t): void {
            $step = new ZitadelStateStep(new Secure());
            $request = $step->prepare(new ZitadelAuthorizeRequest());
            $good = new ZitadelAuthorizeAnswer(['state' => $request->state], (string) $request->state, new ZitadelIssuer('https://a.test'));
            self::assertSame($good, $step->accept($good));
        }];
        yield 'refuses another state' => [static function (self $t): void {
            $step = new ZitadelStateStep(new Secure());
            $request = $step->prepare(new ZitadelAuthorizeRequest());
            $t->expectException(ZitadelCallbackInvalidException::class);
            $step->accept(new ZitadelAuthorizeAnswer(['state' => 'other'], (string) $request->state, new ZitadelIssuer('https://a.test')));
        }];
        yield 'refuses an empty state' => [static function (self $t): void {
            $step = new ZitadelStateStep(new Secure());
            $request = $step->prepare(new ZitadelAuthorizeRequest());
            $t->expectException(ZitadelCallbackInvalidException::class);
            $step->accept(new ZitadelAuthorizeAnswer(['state' => ''], (string) $request->state, new ZitadelIssuer('https://a.test')));
        }];
        yield 'a parameter of the answer' => [static function (self $t): void {
            self::assertSame('b', new ZitadelAuthorizeAnswer(['a' => 'b'], 's', new ZitadelIssuer('https://a.test'))->parameter('a'));
        }];
        yield 'a list is no parameter' => [static function (self $t): void {
            self::assertNull(new ZitadelAuthorizeAnswer(['l' => ['x']], 's', new ZitadelIssuer('https://a.test'))->parameter('l'));
        }];
        yield 'a broken random source' => [static function (self $t): void {
            $broken = new class implements CryptoSafeEngine {
                public function generate(): string
                {
                    return '';
                }
            };
            $t->expectException(\Random\BrokenRandomEngineError::class);
            new ZitadelStateStep($broken)->prepare(new ZitadelAuthorizeRequest());
        }];
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('pkceCases')]
    public function testPkceStep(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function pkceCases(): iterable
    {
        yield 'a verifier of 43 characters' => [static function (self $t): void {
            $request = new ZitadelPkceStep(new Secure())->prepare(new ZitadelAuthorizeRequest());
            self::assertSame(43, strlen((string) $request->verifier));
        }];
        yield 'the challenge of the verifier' => [static function (self $t): void {
            $request = new ZitadelPkceStep(new Secure())->prepare(new ZitadelAuthorizeRequest());
            self::assertSame(self::hash((string) $request->verifier), $request->parameters['code_challenge'] ?? null);
        }];
        yield 'the method S256' => [static function (self $t): void {
            $request = new ZitadelPkceStep(new Secure())->prepare(new ZitadelAuthorizeRequest());
            self::assertSame('S256', $request->parameters['code_challenge_method'] ?? null);
        }];
        yield 'the verifier is never sent' => [static function (self $t): void {
            $request = new ZitadelPkceStep(new Secure())->prepare(new ZitadelAuthorizeRequest());
            self::assertStringNotContainsString((string) $request->verifier, http_build_query($request->parameters));
        }];
        yield 'refuses an answer without the verifier' => [static function (self $t): void {
            $t->expectException(ZitadelCallbackInvalidException::class);
            new ZitadelPkceStep(new Secure())->accept(new ZitadelAuthorizeAnswer([], 's', new ZitadelIssuer('https://a.test')));
        }];
    }

    /** @param array<string, string> $parameters */
    #[TestWith([['iss' => 'https://a.test'], true, true], 'equal')]
    #[TestWith([[], false, true], 'absent, optional')]
    #[TestWith([[], true, false], 'absent, required')]
    #[TestWith([['iss' => 'https://evil.test'], false, false], 'other')]
    public function testIssuerStep(array $parameters, bool $required, bool $ok): void
    {
        $answer = new ZitadelAuthorizeAnswer($parameters, 's', new ZitadelIssuer('https://a.test'), $required);
        if (!$ok) {
            $this->expectException(ZitadelIssuerMismatchException::class);
        }

        self::assertSame($answer, new ZitadelIssuerStep()->accept($answer));
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('stepCases')]
    public function testResourceAndAssuranceSteps(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function stepCases(): iterable
    {
        yield 'two resources' => [static function (self $t): void {
            $two = new ZitadelResourceStep(new ZitadelResourceUrl('https://a.test'), new ZitadelResourceUrl('https://b.test'))->prepare(new ZitadelAuthorizeRequest());
            self::assertSame(['resource' => ['https://a.test', 'https://b.test']], $two->parameters);
        }];
        yield 'one resource' => [static function (self $t): void {
            $one = new ZitadelResourceStep(new ZitadelResourceUrl('https://api.test'))->prepare(new ZitadelAuthorizeRequest());
            self::assertSame(['resource' => 'https://api.test'], $one->parameters);
        }];
        yield 'an assurance' => [static function (self $t): void {
            $strong = new ZitadelAssuranceStep(new ZitadelAssurance(mfa: true, maxAge: new \DateInterval('PT1H')), ['mfa'])->prepare(new ZitadelAuthorizeRequest());
            self::assertSame(['acr_values' => 'mfa', 'max_age' => '3600'], $strong->parameters);
        }];
        yield 'a request is not changed' => [static function (self $t): void {
            $empty = new ZitadelAuthorizeRequest();
            (void) $empty->withParameter('a', 'b');
            self::assertSame([], $empty->parameters);
        }];
        yield 'a changed request holds the values' => [static function (self $t): void {
            $full = new ZitadelAuthorizeRequest()->withParameter('a', 'b')->withState('s')->withNonce('n')->withVerifier('v');
            self::assertSame([['a' => 'b'], 's', 'n', 'v'], [$full->parameters, $full->state, $full->nonce, $full->verifier]);
        }];
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('assuranceCases')]
    public function testAssuranceMet(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function assuranceCases(): iterable
    {
        yield 'the acr value' => [static function (self $t): void {
            $minute = new ZitadelAssurance(mfa: true, maxAge: new \DateInterval('PT60S'));
            self::assertTrue($minute->isMet('mfa', [], 10_000, 10_000, ['mfa'], 0));
        }];
        yield 'the amr value' => [static function (self $t): void {
            $minute = new ZitadelAssurance(mfa: true, maxAge: new \DateInterval('PT60S'));
            self::assertTrue($minute->isMet(null, ['mfa'], 10_000, 10_000, ['mfa'], 0));
        }];
        yield 'at the maximum age' => [static function (self $t): void {
            $minute = new ZitadelAssurance(mfa: true, maxAge: new \DateInterval('PT60S'));
            self::assertTrue($minute->isMet('mfa', [], 9_940, 10_000, ['mfa'], 0));
        }];
        yield 'past the maximum age' => [static function (self $t): void {
            $minute = new ZitadelAssurance(mfa: true, maxAge: new \DateInterval('PT60S'));
            self::assertFalse($minute->isMet('mfa', [], 9_939, 10_000, ['mfa'], 0));
        }];
        yield 'a password only' => [static function (self $t): void {
            $minute = new ZitadelAssurance(mfa: true, maxAge: new \DateInterval('PT60S'));
            self::assertFalse($minute->isMet('pwd', ['pwd'], 10_000, 10_000, ['mfa'], 0));
        }];
        yield 'an hour old' => [static function (self $t): void {
            $minute = new ZitadelAssurance(mfa: true, maxAge: new \DateInterval('PT60S'));
            self::assertFalse($minute->isMet('mfa', [], 6_400, 10_000, ['mfa'], 0));
        }];
        yield 'no login time' => [static function (self $t): void {
            $minute = new ZitadelAssurance(mfa: true, maxAge: new \DateInterval('PT60S'));
            self::assertFalse($minute->isMet('mfa', [], null, 10_000, ['mfa'], 0));
        }];
        yield 'another acr' => [static function (self $t): void {
            self::assertFalse(new ZitadelAssurance(acr: ['x'])->isMet('y', [], 10_000, 10_000, ['mfa'], 0));
        }];
        yield 'a zero age is refused' => [static function (self $t): void {
            $t->expectException(ZitadelConfigInvalidException::class);
            new ZitadelAssurance(maxAge: new \DateInterval('PT0S'));
        }];
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('jsonCases')]
    public function testAssuranceHasOneJsonForm(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function jsonCases(): iterable
    {
        yield 'written' => [static function (self $t): void {
            $json = json_encode(new ZitadelAssurance(true, new \DateInterval('PT300S'), ['a']), JSON_THROW_ON_ERROR);
            self::assertSame('{"mfa":true,"maxAgeSeconds":300,"acrValues":["a"]}', $json);
        }];
        yield 'read back' => [static function (self $t): void {
            $json = json_encode(new ZitadelAssurance(true, new \DateInterval('PT300S'), ['a']), JSON_THROW_ON_ERROR);
            $back = ZitadelAssurance::fromArray(json_decode($json, true));
            self::assertSame([true, 300, ['a']], [$back?->mfa, $back?->maxAgeSeconds, $back?->acr]);
        }];
        yield 'an empty one' => [static function (self $t): void {
            self::assertSame('{}', json_encode(new ZitadelAssurance()));
        }];
    }

    #[DataProvider('pkceVectors')]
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

    /** @return iterable<string, array{string, string}> */
    public static function pkceVectors(): iterable
    {
        foreach (self::PKCE as $index => $case) {
            yield (string) $index => [$case['verifier'], $case['challenge']];
        }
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
