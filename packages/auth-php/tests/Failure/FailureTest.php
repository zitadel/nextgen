<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Failure;

use Nyholm\Psr7\Factory\Psr17Factory;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\Attributes\TestWith;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelAssuranceRequiredException;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelAuthExceptionInterface;
use Zitadel\Auth\Failure\ZitadelChallenge;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelLoginRefusedException;
use Zitadel\Auth\Failure\ZitadelLoginRequiredException;
use Zitadel\Auth\Failure\ZitadelProblem;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Failure\ZitadelTemporaryException;
use Zitadel\Auth\Failure\ZitadelTryAgainException;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Tests\Vectors;

final class FailureTest extends TestCase
{
    /** @param \Closure(self): void $case */
    #[DataProvider('causes')]
    public function testErrorMatchesCodeAndCause(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function causes(): iterable
    {
        yield 'not another error' => [static function (self $t): void {
            $cause = new \RuntimeException('cancelled');
            $error = new ZitadelServerUnavailableException('wrapped', $cause);
            self::assertNotContains(ZitadelTryAgainException::class, [$error::class, ...class_parents($error)]);
        }];
        yield 'its code' => [static function (self $t): void {
            $cause = new \RuntimeException('cancelled');
            $error = new ZitadelServerUnavailableException('wrapped', $cause);
            self::assertSame(ZitadelErrorCode::ServerUnavailable, $error->errorCode);
        }];
        yield 'its cause' => [static function (self $t): void {
            $cause = new \RuntimeException('cancelled');
            $error = new ZitadelServerUnavailableException('wrapped', $cause);
            self::assertSame($cause, $error->getPrevious());
        }];
        yield 'the interface is throwable' => [static function (self $t): void {
            self::assertContains(\Throwable::class, class_implements(ZitadelAuthExceptionInterface::class));
        }];
        yield 'try again is temporary' => [static function (self $t): void {
            self::assertInstanceOf(ZitadelTemporaryException::class, new ZitadelTryAgainException());
        }];
        yield 'try again is an auth error' => [static function (self $t): void {
            self::assertInstanceOf(ZitadelAuthException::class, new ZitadelTryAgainException());
        }];
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('descriptions')]
    public function testErrorMessageHidesServerDescription(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function descriptions(): iterable
    {
        yield 'the message' => [static function (self $t): void {
            $cause = new \RuntimeException('network');
            $error = new ZitadelServerRefusedException('Refused.', $cause, 'RFC 9126', 'invalid_grant', 'code abc123');
            self::assertSame('Refused.', $error->getMessage());
        }];
        yield 'no description in the message' => [static function (self $t): void {
            $cause = new \RuntimeException('network');
            $error = new ZitadelServerRefusedException('Refused.', $cause, 'RFC 9126', 'invalid_grant', 'code abc123');
            self::assertStringNotContainsString('abc123', $error->getMessage());
        }];
        yield 'the cause' => [static function (self $t): void {
            $cause = new \RuntimeException('network');
            $error = new ZitadelServerRefusedException('Refused.', $cause, 'RFC 9126', 'invalid_grant', 'code abc123');
            self::assertSame($cause, $error->getPrevious());
        }];
        yield 'the standard' => [static function (self $t): void {
            $cause = new \RuntimeException('network');
            $error = new ZitadelServerRefusedException('Refused.', $cause, 'RFC 9126', 'invalid_grant', 'code abc123');
            self::assertSame('RFC 9126', $error->standard);
        }];
        yield 'the server error' => [static function (self $t): void {
            $cause = new \RuntimeException('network');
            $error = new ZitadelServerRefusedException('Refused.', $cause, 'RFC 9126', 'invalid_grant', 'code abc123');
            self::assertSame('invalid_grant', $error->serverError);
        }];
        yield 'the server description' => [static function (self $t): void {
            $cause = new \RuntimeException('network');
            $error = new ZitadelServerRefusedException('Refused.', $cause, 'RFC 9126', 'invalid_grant', 'code abc123');
            self::assertSame('code abc123', $error->serverDescription);
        }];
    }

    #[TestWith([ZitadelErrorCode::CallbackInvalid, 400, false], 'CallbackInvalid')]
    #[TestWith([ZitadelErrorCode::TokenExpired, 401, false], 'TokenExpired')]
    #[TestWith([ZitadelErrorCode::PermissionMissing, 403, false], 'PermissionMissing')]
    #[TestWith([ZitadelErrorCode::LoginRefused, 403, false], 'LoginRefused')]
    #[TestWith([ZitadelErrorCode::ConfigInvalid, 500, false], 'ConfigInvalid')]
    #[TestWith([ZitadelErrorCode::ServerRefused, 502, false], 'ServerRefused')]
    #[TestWith([ZitadelErrorCode::TryAgain, 503, true], 'TryAgain')]
    #[TestWith([ZitadelErrorCode::StoreUnavailable, 503, true], 'StoreUnavailable')]
    public function testCodes(ZitadelErrorCode $code, int $status, bool $temporary): void
    {
        self::assertSame($status, $code->httpStatus());
        self::assertSame($temporary, is_subclass_of('Zitadel\\Auth\\Failure\\Zitadel' . $code->name . 'Exception', ZitadelTemporaryException::class));
    }

    #[DataProvider('codes')]
    public function testCodeOf(ZitadelErrorCode $code): void
    {
        $class = new \ReflectionClass('Zitadel\\Auth\\Failure\\Zitadel' . $code->name . 'Exception');
        $error = $code === ZitadelErrorCode::ConfigInvalid ? new ZitadelConfigInvalidException('issuer', 'is missing') : $class->newInstance();

        self::assertInstanceOf(ZitadelAuthException::class, $error);
        self::assertSame($code, $error->errorCode);
        self::assertSame($error instanceof ZitadelTemporaryException, $error->temporary);
        $this->carriesItsDetails($code);
    }

    /** @return iterable<string, array{ZitadelErrorCode}> */
    public static function codes(): iterable
    {
        foreach (ZitadelErrorCode::cases() as $code) {
            yield $code->value => [$code];
        }
    }

    /** What some codes add to the base class. */
    private function carriesItsDetails(ZitadelErrorCode $code): void
    {
        if ($code === ZitadelErrorCode::LoginRefused) {
            self::assertSame($code, ZitadelLoginRefusedException::because('blocked')->errorCode);
        } elseif ($code === ZitadelErrorCode::ConfigInvalid) {
            $config = new ZitadelConfigInvalidException('issuer', 'is missing');
            self::assertSame(['issuer', 'Invalid configuration "issuer": is missing'], [$config->field, $config->getMessage()]);
        } elseif ($code === ZitadelErrorCode::LoginRequired) {
            $url = new \Uri\Rfc3986\Uri('https://app.example.com/auth/login');
            self::assertSame($url, new ZitadelLoginRequiredException($url)->loginUrl);
            self::assertNull(new ZitadelLoginRequiredException()->loginUrl);
        } elseif ($code === ZitadelErrorCode::AssuranceRequired) {
            self::assertSame($code, new ZitadelAssuranceRequiredException()->errorCode);
        }
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('problems')]
    public function testProblemWrite(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function problems(): iterable
    {
        yield 'the status' => [static function (self $t): void {
            $factory = new Psr17Factory();
            $response = new ZitadelProblem('about:blank', 'Closed', 409, extensions: ['status' => 200, 'order' => '1'])->toResponse($factory, $factory);
            self::assertSame(409, $response->getStatusCode());
        }];
        yield 'the content type' => [static function (self $t): void {
            $factory = new Psr17Factory();
            $response = new ZitadelProblem('about:blank', 'Closed', 409, extensions: ['status' => 200, 'order' => '1'])->toResponse($factory, $factory);
            self::assertSame('application/problem+json', $response->getHeaderLine('Content-Type'));
        }];
        yield 'never stored' => [static function (self $t): void {
            $factory = new Psr17Factory();
            $response = new ZitadelProblem('about:blank', 'Closed', 409, extensions: ['status' => 200, 'order' => '1'])->toResponse($factory, $factory);
            self::assertSame('no-store', $response->getHeaderLine('Cache-Control'));
        }];
        yield 'extensions do not replace members' => [static function (self $t): void {
            $factory = new Psr17Factory();
            $response = new ZitadelProblem('about:blank', 'Closed', 409, extensions: ['status' => 200, 'order' => '1'])->toResponse($factory, $factory);
            self::assertSame('{"type":"about:blank","title":"Closed","status":409,"order":"1"}', (string) $response->getBody());
        }];
        yield 'the detail and the code' => [static function (self $t): void {
            $factory = new Psr17Factory();
            $detailed = new ZitadelProblem('about:blank', 'Forbidden', 403, 'No role.', ZitadelErrorCode::PermissionMissing)->toResponse($factory, $factory);
            self::assertSame(
                '{"type":"about:blank","title":"Forbidden","status":403,"detail":"No role.","code":"permission_missing"}',
                (string) $detailed->getBody(),
            );
        }];
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('roundTrips')]
    public function testChallengeRoundTrip(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function roundTrips(): iterable
    {
        yield 'quotes and backslashes are escaped' => [static function (self $t): void {
            $challenge = self::challenge();
            self::assertStringContainsString('error_description="say \\"hi\\" \\\\ there"', $challenge->toHeader());
        }];
        yield 'max_age is a number' => [static function (self $t): void {
            $challenge = self::challenge();
            self::assertStringContainsString('max_age=300,', $challenge->toHeader());
        }];
        yield 'the scheme is read back' => [static function (self $t): void {
            $challenge = self::challenge();
            self::assertSame('Bearer', ZitadelChallenge::fromHeader($challenge->toHeader())?->scheme);
        }];
        yield 'the parameters are read back' => [static function (self $t): void {
            $challenge = self::challenge();
            self::assertSame($challenge->parameters, ZitadelChallenge::fromHeader($challenge->toHeader())?->parameters);
        }];
        yield 'a DPoP challenge' => [static function (self $t): void {
            $dpop = new ZitadelChallenge('DPoP', ['scope' => 'read write', 'realm' => 'a "b", \\c']);
            self::assertEquals($dpop, ZitadelChallenge::fromHeader($dpop->toHeader()));
        }];
        yield 'an unquoted value' => [static function (self $t): void {
            self::assertSame(['max_age' => '60'], ZitadelChallenge::fromHeader('Bearer max_age=60')?->parameters);
        }];
        yield 'a bare scheme is read' => [static function (self $t): void {
            self::assertSame([], ZitadelChallenge::fromHeader('Bearer')?->parameters);
        }];
        yield 'a bare scheme is written' => [static function (self $t): void {
            self::assertSame('Bearer', new ZitadelChallenge()->toHeader());
        }];
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('injections')]
    public function testChallengeCannotInjectHeaderLines(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function injections(): iterable
    {
        yield 'an empty header' => [static function (self $t): void {
            self::assertNull(ZitadelChallenge::fromHeader(''));
        }];
        yield 'an open quote' => [static function (self $t): void {
            self::assertNull(ZitadelChallenge::fromHeader('Bearer error="x'));
        }];
        yield 'a repeated parameter' => [static function (self $t): void {
            self::assertNull(ZitadelChallenge::fromHeader('Bearer error="a", error="b"'));
        }];
        yield 'two challenges' => [static function (self $t): void {
            self::assertNull(ZitadelChallenge::fromHeader('Bearer error="a", DPoP algs="ES256"'));
        }];
        yield 'a value that splits the header' => [static function (self $t): void {
            $t->expectException(ZitadelConfigInvalidException::class);
            new ZitadelChallenge('Bearer', ['realm' => "a\r\nX: y"]);
        }];
    }

    public function testParseChallengeWithoutBearer(): void
    {
        self::assertNull(ZitadelChallenge::fromHeader('Basic realm="x"'));
    }

    #[DataProvider('errorVectors')]
    public function testErrorVectors(?string $code, mixed $status, mixed $temporary): void
    {
        if ($code === null) {
            self::assertSame(
                [
                    'assurance_required', 'callback_invalid', 'config_invalid', 'credential_failed', 'issuer_mismatch',
                    'issuer_not_allowed', 'login_refused', 'login_required', 'permission_missing', 'proof_invalid',
                    'proof_repeated', 'renewal_refused', 'server_refused', 'server_unavailable', 'session_too_large',
                    'store_unavailable', 'token_expired', 'token_invalid', 'try_again', 'webhook_invalid',
                ],
                array_column(ZitadelErrorCode::cases(), 'value'),
            );
            $listed = array_map(static fn(array $row): string => Vectors::text($row[0]['code']), array_values([...Vectors::cases('errors', 'codes')]));
            self::assertEqualsCanonicalizing(array_column(ZitadelErrorCode::cases(), 'value'), $listed);

            return;
        }
        $case = ZitadelErrorCode::from($code);
        self::assertSame($status, $case->httpStatus());
        $class = 'Zitadel\\Auth\\Failure\\Zitadel' . $case->name . 'Exception';
        self::assertTrue(class_exists($class), $class);
        self::assertSame($temporary, is_subclass_of($class, ZitadelTemporaryException::class));
    }

    /** @return iterable<string, array{?string, mixed, mixed}> */
    public static function errorVectors(): iterable
    {
        yield 'every code is listed' => [null, null, null];
        foreach (Vectors::cases('errors', 'codes') as [$case]) {
            $code = Vectors::text($case['code']);
            yield $code => [$code, $case['httpStatus'], $case['temporary']];
        }
    }

    /** @param array<string, mixed> $case */
    #[DataProvider('challengeVectors')]
    public function testChallengeVectors(string $part, array $case): void
    {
        if ($part === 'build') {
            $given = self::parameters($case['challenge']);
            // The header writes the parameters in one order in every library.
            $order = array_flip(['realm', 'error', 'error_description', 'scope', 'acr_values', 'max_age', 'resource_metadata']);
            uksort($given, static fn(string $a, string $b): int => $order[$a] <=> $order[$b]);

            self::assertSame($case['header'], new ZitadelChallenge(parameters: $given)->toHeader());
            self::assertSame($given, ZitadelChallenge::fromHeader(Vectors::text($case['header']))?->parameters);

            return;
        }
        $found = array_find(
            array_map(ZitadelChallenge::fromHeader(...), Json::strings($case['headers'])),
            static fn(?ZitadelChallenge $c): bool => $c !== null,
        );

        self::assertSame($case['found'], $found !== null);
        if ($found !== null) {
            self::assertEquals(self::parameters($case['challenge']), $found->parameters);
        }
    }

    /** @return iterable<string, array{string, array<string, mixed>}> */
    public static function challengeVectors(): iterable
    {
        foreach (['build', 'read'] as $part) {
            foreach (Vectors::cases('challenge', $part) as $name => [$case]) {
                yield "$part: $name" => [$part, $case];
            }
        }
    }

    /** @return array<string, string> the parameters of a challenge of the vectors */
    private static function parameters(mixed $challenge): array
    {
        $names = ['error' => 'error', 'errorDescription' => 'error_description', 'scope' => 'scope', 'resourceMetadata' => 'resource_metadata', 'acrValues' => 'acr_values', 'maxAgeSeconds' => 'max_age', 'realm' => 'realm'];
        $out = [];
        foreach (Json::map($challenge) ?? [] as $name => $value) {
            $out[$names[$name]] = is_array($value) ? implode(' ', Json::strings($value)) : (is_int($value) ? (string) $value : Vectors::text($value));
        }

        return $out;
    }

    private static function challenge(): ZitadelChallenge
    {
        return new ZitadelChallenge('Bearer', [
            'error' => 'insufficient_user_authentication', 'error_description' => 'say "hi" \\ there', 'scope' => 'a b',
            'acr_values' => 'mfa', 'max_age' => '300', 'resource_metadata' => 'https://x/.well-known/oauth-protected-resource',
        ]);
    }

    public function testADPoPChallengeNamesTheAlgorithms(): void
    {
        $header = 'DPoP error="use_dpop_nonce", algs="ES256 EdDSA"';
        $challenge = new ZitadelChallenge('DPoP', ['error' => 'use_dpop_nonce', 'algs' => 'ES256 EdDSA']);

        self::assertSame($header, $challenge->toHeader());
        self::assertSame($header, ZitadelChallenge::fromHeader($header)?->toHeader());
    }
}
