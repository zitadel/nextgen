<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Failure;

use Nyholm\Psr7\Factory\Psr17Factory;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\Attributes\TestWith;
use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\Authorize\ZitadelAuthorizeAnswer;
use Zitadel\Auth\Authorize\ZitadelAuthorizeRequest;
use Zitadel\Auth\Authorize\ZitadelAuthorizeStepInterface;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Dialect\ZitadelExpectation;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Dialect\ZitadelTokenVerifierInterface;
use Zitadel\Auth\Failure\ZitadelAssuranceRequiredException;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelAuthExceptionInterface;
use Zitadel\Auth\Failure\ZitadelChallenge;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelLoginRefusedException;
use Zitadel\Auth\Failure\ZitadelLoginRequiredException;
use Zitadel\Auth\Failure\ZitadelPermissionMissingException;
use Zitadel\Auth\Failure\ZitadelProblem;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Failure\ZitadelTemporaryException;
use Zitadel\Auth\Failure\ZitadelTokenExpiredException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Failure\ZitadelTryAgainException;
use Zitadel\Auth\Guard\ZitadelAssuranceGuard;
use Zitadel\Auth\Guard\ZitadelPermissionGuard;
use Zitadel\Auth\Guard\ZitadelRefuse;
use Zitadel\Auth\Guard\ZitadelRejectGuard;
use Zitadel\Auth\Identifier\ZitadelAudience;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Permission\ZitadelAnswer;
use Zitadel\Auth\Permission\ZitadelDeciderInterface;
use Zitadel\Auth\Tests\AuthTestCase;
use Zitadel\Auth\ZitadelAuthOptions;

final class FailureTest extends AuthTestCase
{
    private const array CHALLENGE = [
        'build' => [
            [
                'challenge' => [],
                'header' => 'Bearer',
            ],
            [
                'challenge' => [
                    'error' => 'insufficient_scope',
                    'scope' => [
                        'a',
                        'b',
                    ],
                    'resourceMetadata' => 'https://api.example.com/.well-known/oauth-protected-resource',
                ],
                'header' => 'Bearer error="insufficient_scope", scope="a b", resource_metadata="https://api.example.com/.well-known/oauth-protected-resource"',
            ],
            [
                'challenge' => [
                    'error' => 'insufficient_user_authentication',
                    'acrValues' => [
                        'mfa',
                    ],
                    'maxAgeSeconds' => 300,
                ],
                'header' => 'Bearer error="insufficient_user_authentication", acr_values="mfa", max_age=300',
            ],
        ],
        'read' => [
            [
                'headers' => [
                    'Bearer',
                ],
                'found' => true,
                'challenge' => [],
            ],
            [
                'headers' => [
                    'Basic realm="x"',
                ],
                'found' => false,
            ],
            [
                'headers' => [
                    'bearer error="invalid_token", error_description="a \\"quoted\\", text"',
                ],
                'found' => true,
                'challenge' => [
                    'error' => 'invalid_token',
                    'errorDescription' => 'a "quoted", text',
                ],
            ],
            [
                'headers' => [
                    'Basic x',
                    'Bearer scope="a b", resource_metadata="https://m.example.com/x", max_age="0"',
                ],
                'found' => true,
                'challenge' => [
                    'scope' => [
                        'a',
                        'b',
                    ],
                    'resourceMetadata' => 'https://m.example.com/x',
                    'maxAgeSeconds' => 0,
                ],
            ],
            [
                'headers' => [
                    'DPoP error="use_dpop_nonce"',
                ],
                'found' => true,
                'challenge' => [
                    'error' => 'use_dpop_nonce',
                ],
            ],
        ],
    ];

    private const array ERROR_CODES = [
        [
            'code' => 'assurance_required',
            'temporary' => false,
            'httpStatus' => 401,
            'meaning' => 'The login is too weak or too old for the rule (RFC 9470). The rule needs mfa, an acr value, or a login that is newer than maxAgeSeconds. For mfa, the acr of the login must be one of mfaAcrValues, or the amr claim must contain mfa (RFC 8176)',
            'guard' => [
                'status' => 401,
                'challenge' => 'insufficient_user_authentication',
            ],
        ],
        [
            'code' => 'callback_invalid',
            'temporary' => false,
            'httpStatus' => 400,
            'meaning' => 'The login answer does not match a login attempt: unknown or used state, an attempt older than 10 minutes, or no code',
            'guard' => [
                'status' => 400,
            ],
        ],
        [
            'code' => 'config_invalid',
            'temporary' => false,
            'httpStatus' => 500,
            'meaning' => 'A setting or a part is wrong or missing, or a question about an object has no decider. field names the value',
            'guard' => [
                'status' => 500,
            ],
        ],
        [
            'code' => 'credential_failed',
            'temporary' => true,
            'httpStatus' => 503,
            'meaning' => 'A signer or a key service of the application failed, so the library cannot prove the identity of the application',
            'guard' => [
                'status' => 503,
                'retryAfterSeconds' => 5,
            ],
        ],
        [
            'code' => 'issuer_mismatch',
            'temporary' => false,
            'httpStatus' => 400,
            'meaning' => 'The metadata or the login answer names another issuer (RFC 9207)',
            'guard' => [
                'status' => 400,
            ],
        ],
        [
            'code' => 'issuer_not_allowed',
            'temporary' => false,
            'httpStatus' => 500,
            'meaning' => 'An MCP server names a login server that the application does not accept',
            'guard' => [
                'status' => 500,
            ],
        ],
        [
            'code' => 'login_refused',
            'temporary' => false,
            'httpStatus' => 403,
            'meaning' => 'ZITADEL refused the login, such as with access_denied or invalid_scope, or the login hook refused it',
            'guard' => [
                'status' => 403,
            ],
        ],
        [
            'code' => 'login_required',
            'temporary' => false,
            'httpStatus' => 401,
            'meaning' => 'There is no session, or it ended. loginUrl starts a new login',
            'guard' => [
                'status' => 401,
            ],
        ],
        [
            'code' => 'permission_missing',
            'temporary' => false,
            'httpStatus' => 403,
            'meaning' => 'The caller lacks a scope, a role or a team, the caller is of the wrong kind, or the decider said no',
            'guard' => [
                'status' => 403,
                'challenge' => 'insufficient_scope',
            ],
        ],
        [
            'code' => 'proof_invalid',
            'temporary' => false,
            'httpStatus' => 401,
            'meaning' => 'A DPoP proof or an HTTP signature does not match the token or the request',
            'guard' => [
                'status' => 401,
            ],
        ],
        [
            'code' => 'proof_limit_reached',
            'temporary' => true,
            'httpStatus' => 429,
            'meaning' => 'One user and client hold too many unexpired proofs',
            'guard' => [
                'status' => 429,
                'retryAfterSeconds' => 5,
            ],
        ],
        [
            'code' => 'proof_repeated',
            'temporary' => false,
            'httpStatus' => 401,
            'meaning' => 'A proof or a message was already used',
            'guard' => [
                'status' => 401,
            ],
        ],
        [
            'code' => 'renewal_refused',
            'temporary' => false,
            'httpStatus' => 500,
            'meaning' => 'ZITADEL refused the renewal of a session. ZITADEL v4 sends invalid_request for this, and the library treats it like invalid_grant',
            'guard' => [
                'status' => 500,
            ],
        ],
        [
            'code' => 'server_refused',
            'temporary' => false,
            'httpStatus' => 502,
            'meaning' => 'The server refused a standard that the application uses, such as PAR or a client credential, or its metadata lacks a required address. The library never retries with less security',
            'guard' => [
                'status' => 502,
            ],
        ],
        [
            'code' => 'server_unavailable',
            'temporary' => true,
            'httpStatus' => 503,
            'meaning' => 'The server did not answer in time, the network failed, or the server answered 429 or 5xx',
            'guard' => [
                'status' => 503,
                'retryAfterSeconds' => 5,
            ],
        ],
        [
            'code' => 'session_too_large',
            'temporary' => false,
            'httpStatus' => 500,
            'meaning' => 'The sealed session is larger than a browser accepts in a cookie. The application must keep the session in a store with ZitadelStoredSession',
            'guard' => [
                'status' => 500,
            ],
        ],
        [
            'code' => 'store_unavailable',
            'temporary' => true,
            'httpStatus' => 503,
            'meaning' => 'The session store, the cache or the locker failed',
            'guard' => [
                'status' => 503,
                'retryAfterSeconds' => 5,
            ],
        ],
        [
            'code' => 'token_expired',
            'temporary' => false,
            'httpStatus' => 401,
            'meaning' => 'The token is no longer valid in time, also after leeway',
            'guard' => [
                'status' => 401,
                'challenge' => 'invalid_token',
            ],
        ],
        [
            'code' => 'token_invalid',
            'temporary' => false,
            'httpStatus' => 401,
            'meaning' => 'The signature, the issuer, the audience, the kind or the algorithm of the token is wrong, or the token cannot be opened',
            'guard' => [
                'status' => 401,
                'challenge' => 'invalid_token',
            ],
        ],
        [
            'code' => 'try_again',
            'temporary' => true,
            'httpStatus' => 503,
            'meaning' => 'Another worker renews the same session at this moment, or the rule of FR-028 applies after a refused renewal. The same request can work a moment later',
            'guard' => [
                'status' => 503,
                'retryAfterSeconds' => 5,
            ],
        ],
        [
            'code' => 'webhook_invalid',
            'temporary' => false,
            'httpStatus' => 401,
            'meaning' => 'The signature or the time of a webhook from ZITADEL is wrong',
            'guard' => [
                'status' => 401,
            ],
        ],
    ];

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

    public function testForeignErrorCarriesNoCode(): void
    {
        self::assertNotInstanceOf(ZitadelAuthExceptionInterface::class, new \RuntimeException('x'));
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
        yield 'extensions do not replace members' => [static function (self $t): void {
            $factory = new Psr17Factory();
            $response = new ZitadelProblem('about:blank', 'Closed', 409, extensions: ['status' => 200, 'order' => '1'])->toResponse($factory, $factory);
            self::assertSame('{"status":409,"order":"1","type":"about:blank","title":"Closed"}', (string) $response->getBody());
        }];
        yield 'an unset type is left out' => [static function (self $t): void {
            $factory = new Psr17Factory();
            $response = new ZitadelProblem(null, 'Gesperrt für dich', 403, 'No role.', '/orders/1')->toResponse($factory, $factory);
            self::assertSame(
                '{"title":"Gesperrt für dich","status":403,"detail":"No role.","instance":"/orders/1"}',
                (string) $response->getBody(),
            );
        }];
        yield 'a status that is no error' => [static function (self $t): void {
            $t->expectException(ZitadelConfigInvalidException::class);
            new ZitadelProblem(null, 'Fine', 200);
        }];
        yield 'a status past the error range' => [static function (self $t): void {
            $t->expectException(ZitadelConfigInvalidException::class);
            new ZitadelProblem(null, 'Fine', 600);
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
    public function testErrorVectors(?string $code, mixed $status, mixed $temporary, mixed $guard): void
    {
        if ($code === null) {
            self::assertSame(
                [
                    'assurance_required', 'callback_invalid', 'config_invalid', 'credential_failed', 'issuer_mismatch',
                    'issuer_not_allowed', 'login_refused', 'login_required', 'permission_missing', 'proof_invalid',
                    'proof_limit_reached', 'proof_repeated', 'renewal_refused', 'server_refused', 'server_unavailable', 'session_too_large',
                    'store_unavailable', 'token_expired', 'token_invalid', 'try_again', 'webhook_invalid',
                ],
                array_column(ZitadelErrorCode::cases(), 'value'),
            );
            $listed = array_column(self::ERROR_CODES, 'code');
            self::assertEqualsCanonicalizing(array_column(ZitadelErrorCode::cases(), 'value'), $listed);

            return;
        }
        $case = ZitadelErrorCode::from($code);
        self::assertSame($status, $case->httpStatus());
        $class = 'Zitadel\\Auth\\Failure\\Zitadel' . $case->name . 'Exception';
        self::assertTrue(class_exists($class), $class);
        self::assertSame($temporary, is_subclass_of($class, ZitadelTemporaryException::class));
        $this->answersAs($case, Json::map($guard) ?? []);
    }

    /**
     * The answers of the real routes and guards for one code.
     *
     * @param array<string, mixed> $guard
     */
    private function answersAs(ZitadelErrorCode $code, array $guard): void
    {
        $error = self::error($code);
        $step = new readonly class ($error) implements ZitadelAuthorizeStepInterface {
            public function __construct(private ZitadelAuthException $error) {}

            #[\Override]
            public function prepare(ZitadelAuthorizeRequest $request): ZitadelAuthorizeRequest
            {
                throw $this->error;
            }

            #[\Override]
            public function accept(ZitadelAuthorizeAnswer $answer): ZitadelAuthorizeAnswer
            {
                return $answer;
            }
        };
        $routes = $this->auth(new ZitadelAuthOptions(clock: $this->clock, authorizeSteps: [$step]))->routes();
        $response = $routes->handle($this->request(path: '/auth/login'));
        $retry = isset($guard['retryAfterSeconds']) ? self::text($guard['retryAfterSeconds']) : '';

        self::assertSame($guard['status'], $response->getStatusCode());
        self::assertSame($retry, $response->getHeaderLine('Retry-After'));
        if (isset($guard['challenge'])) {
            $refused = $this->challenged($error);
            self::assertSame($guard['status'] ?? null, $refused->status);
            self::assertSame($guard['challenge'], $refused->challenge?->parameters['error'] ?? null);
        }
    }

    /** The refusal of the guard that sends a challenge for this code. */
    private function challenged(ZitadelAuthException $error): ZitadelRefuse
    {
        $request = $this->request();
        if ($error instanceof ZitadelTokenExpiredException || $error instanceof ZitadelTokenInvalidException) {
            $verifier = new readonly class ($error) implements ZitadelTokenVerifierInterface {
                public function __construct(private ZitadelAuthException $error) {}

                #[\Override]
                public function verify(#[\SensitiveParameter] ZitadelAccessToken $token, ZitadelExpectation $want): ZitadelPrincipal
                {
                    throw $this->error;
                }
            };
            $guard = new ZitadelRejectGuard($verifier, expectation: new ZitadelExpectation($this->issuer->issuer, [new ZitadelAudience('api')]));
            $request = $request->withHeader('Authorization', 'Bearer t');
        } elseif ($error instanceof ZitadelPermissionMissingException) {
            $decider = new class implements ZitadelDeciderInterface {
                #[\Override]
                public function decide(array $questions): array
                {
                    return [new ZitadelAnswer(false)];
                }
            };
            $guard = new ZitadelPermissionGuard($decider, new ZitadelScope('orders'));
            $principal = new ZitadelPrincipal(ZitadelPrincipalKind::User, new ZitadelUserId('u'), new ZitadelClaims(['sub' => 'u']));
            $request = $request->withAttribute(ZitadelPrincipal::class, $principal);
        } else {
            self::assertInstanceOf(ZitadelAssuranceRequiredException::class, $error);
            $guard = new ZitadelAssuranceGuard(new ZitadelAssurance(mfa: true), $this->clock);
            $principal = new ZitadelPrincipal(ZitadelPrincipalKind::User, new ZitadelUserId('u'), new ZitadelClaims(['sub' => 'u']));
            $request = $request->withAttribute(ZitadelPrincipal::class, $principal);
        }
        $result = $guard->decide($request);
        self::assertInstanceOf(ZitadelRefuse::class, $result);

        return $result;
    }

    private static function error(ZitadelErrorCode $code): ZitadelAuthException
    {
        $class = 'Zitadel\\Auth\\Failure\\Zitadel' . $code->name . 'Exception';
        $error = match ($code) {
            ZitadelErrorCode::ConfigInvalid => new ZitadelConfigInvalidException('field', 'reason'),
            ZitadelErrorCode::LoginRequired => new ZitadelLoginRequiredException(),
            default => new \ReflectionClass($class)->newInstance(),
        };
        self::assertInstanceOf(ZitadelAuthException::class, $error);

        return $error;
    }

    /** @return iterable<string, array{?string, mixed, mixed}> */
    public static function errorVectors(): iterable
    {
        yield 'every code is listed' => [null, null, null, null];
        foreach (self::ERROR_CODES as $name => $case) {
            $code = $case['code'];
            yield $code . ' ' . $name => [$code, $case['httpStatus'], $case['temporary'], $case['guard']];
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
            $header = $case['header'];
            assert(is_string($header));

            self::assertSame($header, new ZitadelChallenge(parameters: $given)->toHeader());
            self::assertSame($given, ZitadelChallenge::fromHeader($header)?->parameters);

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
            foreach (self::CHALLENGE[$part] as $name => $case) {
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
            $out[$names[$name]] = is_array($value) ? implode(' ', Json::strings($value)) : self::text($value);
        }

        return $out;
    }

    /** @throws \RuntimeException when the value of a vector is neither text nor a whole number */
    private static function text(mixed $value): string
    {
        if (is_string($value)) {
            return $value;
        }
        if (is_int($value)) {
            return (string) $value;
        }

        throw new \RuntimeException('The value of the vector is neither text nor a whole number.');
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

    public function testADPoPChallengeWritesMetadataBeforeAlgs(): void
    {
        $challenge = new ZitadelChallenge('DPoP', ['resource_metadata' => 'https://a.example/m', 'algs' => 'ES256 EdDSA']);

        self::assertSame('DPoP resource_metadata="https://a.example/m", algs="ES256 EdDSA"', $challenge->toHeader());
        self::assertSame(
            ['resource_metadata' => 'https://a.example/m', 'algs' => 'ES256 EdDSA'],
            ZitadelChallenge::fromHeader($challenge->toHeader())?->parameters,
        );
    }
}
