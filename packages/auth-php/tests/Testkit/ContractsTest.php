<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Testkit;

use Nyholm\Psr7\Factory\Psr17Factory;
use Nyholm\Psr7\Request;
use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\AssertionFailedError;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\Attributes\TestWith;
use PHPUnit\Framework\TestCase;
use Psr\Clock\ClockInterface;
use Psr\Http\Message\RequestInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\Authorize\ZitadelAssuranceStep;
use Zitadel\Auth\Authorize\ZitadelAuthorizeStepInterface;
use Zitadel\Auth\Authorize\ZitadelIssuerStep;
use Zitadel\Auth\Authorize\ZitadelPkceStep;
use Zitadel\Auth\Authorize\ZitadelResourceStep;
use Zitadel\Auth\Authorize\ZitadelStateStep;
use Zitadel\Auth\Client\ZitadelFixedRegistration;
use Zitadel\Auth\Client\ZitadelMemoryTokenStore;
use Zitadel\Auth\Client\ZitadelRegistrationInterface;
use Zitadel\Auth\Client\ZitadelTokenStoreInterface;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Config\ZitadelLifetime;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Credential\ZitadelCredentialInterface;
use Zitadel\Auth\Credential\ZitadelPublicCredential;
use Zitadel\Auth\Credential\ZitadelRefreshToken;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Credential\ZitadelSecretCredential;
use Zitadel\Auth\Dialect\ZitadelDialectInterface;
use Zitadel\Auth\Dialect\ZitadelExpectation;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Dialect\ZitadelTokenVerifierInterface;
use Zitadel\Auth\Dialect\ZitadelV4Dialect;
use Zitadel\Auth\Dialect\ZitadelV5Dialect;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Grant\ZitadelAssertionGrant;
use Zitadel\Auth\Grant\ZitadelCodeGrant;
use Zitadel\Auth\Grant\ZitadelGrantInterface;
use Zitadel\Auth\Grant\ZitadelRefreshGrant;
use Zitadel\Auth\Grant\ZitadelServiceGrant;
use Zitadel\Auth\Grant\ZitadelTokenSet;
use Zitadel\Auth\Guard\ZitadelGuardInterface;
use Zitadel\Auth\Guard\ZitadelLoginGuard;
use Zitadel\Auth\Guard\ZitadelProceed;
use Zitadel\Auth\Guard\ZitadelRefuse;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Internal\RefuseAll;
use Zitadel\Auth\Internal\SystemClock;
use Zitadel\Auth\Jose\ZitadelAlgorithmInterface;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Jose\ZitadelDecrypterInterface;
use Zitadel\Auth\Jose\ZitadelPemDecrypter;
use Zitadel\Auth\Jose\ZitadelPemSigner;
use Zitadel\Auth\Jose\ZitadelSignerInterface;
use Zitadel\Auth\Jose\ZitadelStandardAlgorithms;
use Zitadel\Auth\Login\ZitadelLoginHookInterface;
use Zitadel\Auth\Login\ZitadelRedirect;
use Zitadel\Auth\Logout\ZitadelLogoutReceiverInterface;
use Zitadel\Auth\Metadata\ZitadelServerMetadata;
use Zitadel\Auth\Permission\ZitadelDeciderInterface;
use Zitadel\Auth\Permission\ZitadelQuestion;
use Zitadel\Auth\Permission\ZitadelRoleDecider;
use Zitadel\Auth\Port\ZitadelAddOutcome;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelFileLocker;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Port\ZitadelLockerInterface;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Port\ZitadelQuota;
use Zitadel\Auth\Proof\ZitadelHttpSignatureChecker;
use Zitadel\Auth\Proof\ZitadelHttpSignatureSender;
use Zitadel\Auth\Proof\ZitadelProofCheckerInterface;
use Zitadel\Auth\Proof\ZitadelProofSenderInterface;
use Zitadel\Auth\Proof\ZitadelReplayGuard;
use Zitadel\Auth\Session\ZitadelCookieSession;
use Zitadel\Auth\Session\ZitadelMemoryStore;
use Zitadel\Auth\Session\ZitadelSessionIndexInterface;
use Zitadel\Auth\Session\ZitadelSessions;
use Zitadel\Auth\Session\ZitadelStoredSession;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Session\ZitadelUserSessionSourceInterface;
use Zitadel\Auth\Session\ZitadelUserSessionStoreInterface;
use Zitadel\Auth\Testkit\ZitadelAlgorithmContract;
use Zitadel\Auth\Testkit\ZitadelAuthorizeStepContract;
use Zitadel\Auth\Testkit\ZitadelCacheContract;
use Zitadel\Auth\Testkit\ZitadelClockContract;
use Zitadel\Auth\Testkit\ZitadelCredentialContract;
use Zitadel\Auth\Testkit\ZitadelDeciderContract;
use Zitadel\Auth\Testkit\ZitadelDecrypterContract;
use Zitadel\Auth\Testkit\ZitadelDialectContract;
use Zitadel\Auth\Testkit\ZitadelFakeIssuer;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Testkit\ZitadelGrantContract;
use Zitadel\Auth\Testkit\ZitadelGuardContract;
use Zitadel\Auth\Testkit\ZitadelLockerContract;
use Zitadel\Auth\Testkit\ZitadelLoginHookContract;
use Zitadel\Auth\Testkit\ZitadelLogoutReceiverContract;
use Zitadel\Auth\Testkit\ZitadelProofCheckerContract;
use Zitadel\Auth\Testkit\ZitadelProofSenderContract;
use Zitadel\Auth\Testkit\ZitadelRegistrationContract;
use Zitadel\Auth\Testkit\ZitadelSessionIndexContract;
use Zitadel\Auth\Testkit\ZitadelSignerContract;
use Zitadel\Auth\Testkit\ZitadelTokenSourceContract;
use Zitadel\Auth\Testkit\ZitadelTokenStoreContract;
use Zitadel\Auth\Testkit\ZitadelTokenVerifierContract;
use Zitadel\Auth\Testkit\ZitadelUserSessionSourceContract;
use Zitadel\Auth\Testkit\ZitadelUserSessionStoreContract;
use Zitadel\Auth\Tests\TestKeys;
use Zitadel\Auth\Token\ZitadelTokenSourceInterface;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

final class ContractsTest extends TestCase
{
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
                    'token' => 'W10.27KPwVMxDUWNi3YjV8SD35q2HqD6UFDHN4meIMAFMDfAltYwWJ7VcyJVa9SY56uTQ6ngUBh3jysZbBPsjrfioVbXvD5IX2NUtmiPolXYcHxatM70nUYPhf9bMpcE_ZO4xTsqKH-Fgltb1C6Ye-G6p2QgwhY-8jtvqgnVvmSFR5zeRe0cv4DLqLxhKgMajVCrchwGvenUJhYQal-OT0TI2da9dHEp9I2x9iXz5WDvyVo7bDxAEc_JmkyxoysfZam3QU6owEREva6f3QAkIIZhxJIAuO_8ydToj0BeAwdRP2p7t5ebn8Dz9E2Wub6g7AvxE9Y5EAo6aUVa8h4tKHjNJA.hCVD125BMpGdXIxz.AqfTrzE.UfIBQI-7rb-ATEmAXMbZRg',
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

    /** @param list<mixed> $arguments */
    #[DataProvider('applicationContractsRules')]
    public function testApplicationContracts(TestCase $contract, string $rule, array $arguments, bool $refused): void
    {
        self::holds($contract, $rule, $arguments, $refused);
    }

    /** @return iterable<string, array{TestCase, string, list<mixed>, bool}> */
    public static function applicationContractsRules(): iterable
    {
        yield from self::rules(new class ('contract') extends ZitadelLogoutReceiverContract {
            #[\Override]
            protected function createReceiver(): ZitadelLogoutReceiverInterface
            {
                $issuer = ZitadelFakeIssuer::create();
                $secrets = [new ZitadelSecret(str_repeat('k', 32))];
                $lifetime = new ZitadelLifetime(new \DateInterval('PT1H'), new \DateInterval('PT8H'));
                $config = new ZitadelAuthConfig(
                    $issuer->issuer,
                    new ZitadelClientId('app'),
                    new ZitadelSecret('client-secret'),
                    'https://app.example.com/auth/callback',
                    $secrets,
                    $lifetime,
                );
                $store = new ZitadelStoredSession(new ZitadelMemoryStore(), new ZitadelSealer($secrets), $lifetime, new ZitadelFixedClock());
                $options = new ZitadelAuthOptions(sessionSource: $store);

                return new ZitadelAuth($config, ZitadelHttpClient::from($issuer->httpClient(), new Psr17Factory()), new ZitadelMemoryCache(), $options)->logout->backChannel();
            }

            #[\Override]
            protected function createRequest(string $body): ServerRequestInterface
            {
                return new ServerRequest('POST', 'https://app.example.com/', ['Content-Type' => 'application/x-www-form-urlencoded'], $body);
            }
        });

        $issuer = ZitadelFakeIssuer::create();
        $auth = new ZitadelAuth($issuer->config(), ZitadelHttpClient::from($issuer->httpClient(), new Psr17Factory()), new ZitadelMemoryCache());
        $api = $auth->resource(new ZitadelResourceUrl('https://api.example.com'));
        $case = new class ('contract') extends ZitadelTokenVerifierContract {
            public ZitadelTokenVerifierInterface $part;
            public ZitadelExpectation $want;
            public ZitadelAccessToken $good;

            #[\Override]
            protected function createVerifier(): ZitadelTokenVerifierInterface
            {
                return $this->part;
            }

            #[\Override]
            protected function createExpectation(): ZitadelExpectation
            {
                return $this->want;
            }

            #[\Override]
            protected function createToken(): ZitadelAccessToken
            {
                return $this->good;
            }
        };
        $case->part = $auth->verifiers->local();
        $case->want = $api->expectation();
        $case->good = $issuer->user('ada')->token('https://api.example.com');
        yield from self::rules($case, ['testRefusesAForgedToken', 'testRefusesATokenForAnotherAudience']);

        $sessions = new ZitadelSessions(
            new ZitadelCookieSession(
                new ZitadelSealer([new ZitadelSecret(str_repeat('k', 32))]),
                new ZitadelLifetime(new \DateInterval('PT1H'), new \DateInterval('PT8H')),
                new ZitadelFixedClock(),
            ),
            null,
            new ZitadelFixedClock(),
        );
        foreach ([$api->guard(), new ZitadelLoginGuard($sessions, new ZitadelV4Dialect()), new RefuseAll()] as $guard) {
            $case = new class ('contract') extends ZitadelGuardContract {
                public ZitadelGuardInterface $part;

                #[\Override]
                protected function createGuard(): ZitadelGuardInterface
                {
                    return $this->part;
                }

                #[\Override]
                protected function createRequest(): ServerRequestInterface
                {
                    return new ServerRequest('GET', 'https://app.example.com/private');
                }
            };
            $case->part = $guard;
            yield from self::rules($case);
        }

        yield from self::rules(new class ('contract') extends ZitadelTokenSourceContract {
            #[\Override]
            protected function createSource(): ZitadelTokenSourceInterface
            {
                return new class implements ZitadelTokenSourceInterface {
                    #[\Override]
                    public function token(): ZitadelAccessToken
                    {
                        return new ZitadelAccessToken('token');
                    }
                };
            }
        });
        yield from self::rules(new class ('contract') extends ZitadelLoginHookContract {
            #[\Override]
            protected function createHook(): ZitadelLoginHookInterface
            {
                return new class implements ZitadelLoginHookInterface {
                    #[\Override]
                    public function afterLogin(ZitadelUserSession $session): ZitadelUserSession
                    {
                        return $session;
                    }
                };
            }

            #[\Override]
            protected function createSession(): ZitadelUserSession
            {
                return new ZitadelUserSession(
                    new ZitadelSessionId('s'),
                    new ZitadelUserId('u'),
                    new ZitadelTokenSet(new ZitadelAccessToken('a')),
                    1_700_000_000,
                    1_700_000_000,
                    new ZitadelFixedClock(1_700_000_000),
                );
            }
        });

        foreach ([new ZitadelV4Dialect(), new ZitadelV5Dialect()] as $dialect) {
            $case = new class ('contract') extends ZitadelDialectContract {
                public ZitadelDialectInterface $part;

                #[\Override]
                protected function createDialect(): ZitadelDialectInterface
                {
                    return $this->part;
                }
            };
            $case->part = $dialect;
            yield from self::rules($case, ['testRefusesClaimsWithoutASubject']);
        }

        yield from self::rules(new class ('contract') extends ZitadelRegistrationContract {
            #[\Override]
            protected function createRegistration(): ZitadelRegistrationInterface
            {
                return new ZitadelFixedRegistration(new ZitadelIssuer('https://login.test'), new ZitadelClientId('app'));
            }

            #[\Override]
            protected function createServer(): ZitadelServerMetadata
            {
                return ZitadelServerMetadata::fromArray(new ZitadelIssuer('https://login.test'), ['issuer' => 'https://login.test']);
            }
        });
        yield from self::rules(new class ('contract') extends ZitadelTokenStoreContract {
            #[\Override]
            protected function createStore(): ZitadelTokenStoreInterface
            {
                return new ZitadelMemoryTokenStore();
            }
        });
    }

    /** @param list<mixed> $arguments */
    #[DataProvider('credentialAndGrantContractsRules')]
    public function testCredentialAndGrantContracts(TestCase $contract, string $rule, array $arguments, bool $refused): void
    {
        self::holds($contract, $rule, $arguments, $refused);
    }

    /** @return iterable<string, array{TestCase, string, list<mixed>, bool}> */
    public static function credentialAndGrantContractsRules(): iterable
    {
        $secret = new ZitadelSecret('0123456789abcdef0123456789abcdef');
        foreach ([
            new ZitadelPublicCredential(new ZitadelClientId('app')),
            new ZitadelSecretCredential(new ZitadelClientId('app'), $secret),
        ] as $credential) {
            $case = new class ('contract') extends ZitadelCredentialContract {
                public ZitadelCredentialInterface $part;

                #[\Override]
                protected function createCredential(): ZitadelCredentialInterface
                {
                    return $this->part;
                }
            };
            $case->part = $credential;
            yield from self::rules($case);
        }
        foreach ([
            new ZitadelCodeGrant('c', 'https://app.example.com/cb', 'v'),
            new ZitadelRefreshGrant(new ZitadelRefreshToken('r')),
            new ZitadelServiceGrant(),
            new ZitadelAssertionGrant(self::signer(), new ZitadelUserId('u'), new ZitadelIssuer('https://id.example.com'), new SystemClock()),
        ] as $grant) {
            $case = new class ('contract') extends ZitadelGrantContract {
                public ZitadelGrantInterface $part;

                #[\Override]
                protected function createGrant(): ZitadelGrantInterface
                {
                    return $this->part;
                }
            };
            $case->part = $grant;
            yield from self::rules($case);
        }
    }

    /** @param list<mixed> $arguments */
    #[DataProvider('deciderContractRules')]
    public function testDeciderContract(TestCase $contract, string $rule, array $arguments, bool $refused): void
    {
        self::holds($contract, $rule, $arguments, $refused);
    }

    /** @return iterable<string, array{TestCase, string, list<mixed>, bool}> */
    public static function deciderContractRules(): iterable
    {
        yield from self::rules(new class ('contract') extends ZitadelDeciderContract {
            #[\Override]
            protected function createDecider(): ZitadelDeciderInterface
            {
                return new ZitadelRoleDecider();
            }

            #[\Override]
            protected function createQuestions(): array
            {
                $user = new ZitadelPrincipal(ZitadelPrincipalKind::User, new ZitadelUserId('u'), new ZitadelClaims([]), roles: ['a' => []]);

                return [new ZitadelQuestion($user, new ZitadelRole('a')), new ZitadelQuestion($user, new ZitadelRole('b'))];
            }
        });
    }

    /** @param list<mixed> $arguments */
    #[DataProvider('keyContractsRules')]
    public function testKeyContracts(TestCase $contract, string $rule, array $arguments, bool $refused): void
    {
        self::holds($contract, $rule, $arguments, $refused);
    }

    /** @return iterable<string, array{TestCase, string, list<mixed>, bool}> */
    public static function keyContractsRules(): iterable
    {
        $signer = self::signer();
        $case = new class ('contract') extends ZitadelSignerContract {
            public ZitadelSignerInterface $part;

            #[\Override]
            protected function createSigner(): ZitadelSignerInterface
            {
                return $this->part;
            }
        };
        $case->part = $signer;
        yield from self::rules($case);

        $case = new class ('contract') extends ZitadelAlgorithmContract {
            /** @var \Closure(): ZitadelSignerInterface */
            public \Closure $make;

            #[\Override]
            protected function createAlgorithm(): ZitadelAlgorithmInterface
            {
                $algorithm = ZitadelStandardAlgorithms::named('ES256');
                self::assertNotNull($algorithm);

                return $algorithm;
            }

            #[\Override]
            protected function createSigner(): ZitadelSignerInterface
            {
                return ($this->make)();
            }
        };
        $case->make = self::signer(...);
        yield from self::rules($case);

        $cases = self::jwe()['cases'];
        $case = new class ('contract') extends ZitadelDecrypterContract {
            public string $pem;
            public string $sealed;

            #[\Override]
            protected function createDecrypter(): ZitadelDecrypterInterface
            {
                return ZitadelPemDecrypter::fromPem($this->pem);
            }

            #[\Override]
            protected function token(): string
            {
                return $this->sealed;
            }

            #[\Override]
            protected function plaintext(): string
            {
                return 'hello';
            }
        };
        $case->pem = self::jwe()['privateKeyPem'];
        $case->sealed = $cases[0]['token'];
        yield from self::rules($case, ['testRefusesAChangedToken', 'testRefusesWhatIsNotEncrypted']);
    }

    /** @param list<mixed> $arguments */
    #[DataProvider('portContractsRules')]
    public function testPortContracts(TestCase $contract, string $rule, array $arguments, bool $refused): void
    {
        self::holds($contract, $rule, $arguments, $refused);
    }

    /** @return iterable<string, array{TestCase, string, list<mixed>, bool}> */
    public static function portContractsRules(): iterable
    {
        yield from self::rules(new class ('contract') extends ZitadelCacheContract {
            #[\Override]
            protected function createCache(): ZitadelCacheInterface
            {
                return new ZitadelMemoryCache();
            }
        });
        yield from self::rules(new class ('contract') extends ZitadelLockerContract {
            #[\Override]
            protected function createLocker(): ZitadelLockerInterface
            {
                return new ZitadelFileLocker();
            }
        });
        foreach ([new SystemClock(), new ZitadelFixedClock(1000)] as $clock) {
            $case = new class ('contract') extends ZitadelClockContract {
                public ClockInterface $part;

                #[\Override]
                protected function createClock(): ClockInterface
                {
                    return $this->part;
                }
            };
            $case->part = $clock;
            yield from self::rules($case);
        }
    }

    /** @param list<mixed> $arguments */
    #[DataProvider('proofAndStepContractsRules')]
    public function testProofAndStepContracts(TestCase $contract, string $rule, array $arguments, bool $refused): void
    {
        self::holds($contract, $rule, $arguments, $refused);
    }

    /** @return iterable<string, array{TestCase, string, list<mixed>, bool}> */
    public static function proofAndStepContractsRules(): iterable
    {
        $signer = self::signer();
        $sender = new ZitadelHttpSignatureSender($signer, '', new ZitadelFixedClock());
        $case = new class ('contract') extends ZitadelProofSenderContract {
            public ZitadelProofSenderInterface $part;

            #[\Override]
            protected function createSender(): ZitadelProofSenderInterface
            {
                return $this->part;
            }

            #[\Override]
            protected function createRequest(): RequestInterface
            {
                return new Request('GET', 'https://api.test/a');
            }
        };
        $case->part = $sender;
        yield from self::rules($case);

        $case = new class ('contract') extends ZitadelProofCheckerContract {
            public ZitadelProofCheckerInterface $part;

            #[\Override]
            protected function createChecker(): ZitadelProofCheckerInterface
            {
                return $this->part;
            }

            #[\Override]
            protected function createRequest(): ServerRequestInterface
            {
                return new ServerRequest('POST', 'https://api.test/a');
            }
        };
        $case->part = new ZitadelHttpSignatureChecker([$signer->publicKey()], new ZitadelFixedClock(), new ZitadelReplayGuard(new ZitadelMemoryCache()));
        yield from self::rules($case, ['testRefusesARequestWithoutAProof']);

        $random = new \Random\Engine\Secure();
        foreach ([
            new ZitadelStateStep($random),
            new ZitadelPkceStep($random),
            new ZitadelIssuerStep(),
            new ZitadelResourceStep(new ZitadelResourceUrl('https://api.example.com')),
            new ZitadelAssuranceStep(new ZitadelAssurance(), []),
        ] as $step) {
            $case = new class ('contract') extends ZitadelAuthorizeStepContract {
                public ZitadelAuthorizeStepInterface $part;

                #[\Override]
                protected function createStep(): ZitadelAuthorizeStepInterface
                {
                    return $this->part;
                }
            };
            $case->part = $step;
            yield from self::rules($case);
        }
    }

    /** @param list<mixed> $arguments */
    #[DataProvider('sessionContractsRules')]
    public function testSessionContracts(TestCase $contract, string $rule, array $arguments, bool $refused): void
    {
        self::holds($contract, $rule, $arguments, $refused);
    }

    /** @return iterable<string, array{TestCase, string, list<mixed>, bool}> */
    public static function sessionContractsRules(): iterable
    {
        $sealer = new ZitadelSealer([new ZitadelSecret(str_repeat('k', 32))]);
        $lifetime = new ZitadelLifetime(new \DateInterval('PT1H'), new \DateInterval('PT8H'));
        $clock = new ZitadelFixedClock(1_700_000_000);
        foreach ([
            new ZitadelCookieSession($sealer, $lifetime, $clock),
            new ZitadelStoredSession(new ZitadelMemoryStore(), $sealer, $lifetime, $clock),
        ] as $source) {
            $case = new class ('contract') extends ZitadelUserSessionSourceContract {
                public ZitadelUserSessionSourceInterface $part;

                #[\Override]
                protected function createSource(): ZitadelUserSessionSourceInterface
                {
                    return $this->part;
                }

                #[\Override]
                protected function createRequest(array $cookies): ServerRequestInterface
                {
                    return new ServerRequest('GET', 'https://app.example.com/')->withCookieParams($cookies);
                }

                #[\Override]
                protected function createSession(): ZitadelUserSession
                {
                    return new ZitadelUserSession(
                        new ZitadelSessionId('s'),
                        new ZitadelUserId('u'),
                        new ZitadelTokenSet(new ZitadelAccessToken('a')),
                        1_700_000_000,
                        1_700_000_000,
                        new ZitadelFixedClock(1_700_000_000),
                    );
                }
            };
            $case->part = $source;
            yield from self::rules($case);
        }
        yield from self::rules(new class ('contract') extends ZitadelUserSessionStoreContract {
            #[\Override]
            protected function createStore(): ZitadelUserSessionStoreInterface
            {
                return new ZitadelMemoryStore();
            }
        });
        yield from self::rules(new class ('contract') extends ZitadelSessionIndexContract {
            #[\Override]
            protected function createIndex(): ZitadelUserSessionStoreInterface&ZitadelSessionIndexInterface
            {
                return new ZitadelMemoryStore();
            }
        });
    }

    /**
     * One row for each rule of a contract over one part.
     *
     * @param list<string> $refusals the rules whose call must throw
     * @return iterable<string, array{TestCase, string, list<mixed>, bool}>
     */
    private static function rules(TestCase $contract, array $refusals = []): iterable
    {
        $class = new \ReflectionClass($contract);
        $parent = $class->getParentClass();
        self::assertNotFalse($parent);
        $label = $parent->getShortName();
        if ($class->hasProperty('part')) {
            $part = $class->getProperty('part')->getValue($contract);
            self::assertIsObject($part);
            $label .= ' of ' . new \ReflectionClass($part)->getShortName();
        }
        foreach ($class->getMethods(\ReflectionMethod::IS_PUBLIC) as $method) {
            if (!str_starts_with($method->name, 'test')) {
                continue;
            }
            $rows = array_map(
                static fn(\ReflectionAttribute $row): array => $row->newInstance()->data(),
                $method->getAttributes(TestWith::class),
            );
            foreach ($rows === [] ? [[]] : $rows as $index => $row) {
                yield $label . ': ' . $method->name . ($rows === [] ? '' : ' #' . $index)
                    => [$contract, $method->name, array_values($row), in_array($method->name, $refusals, true)];
            }
        }
    }

    public function testTheTokenStoreContractRefusesAStoreThatGivesAValueTwice(): void
    {
        $store = new class (new ZitadelMemoryTokenStore()) implements ZitadelTokenStoreInterface {
            public function __construct(private ZitadelTokenStoreInterface $store) {}

            #[\Override]
            public function get(string $key): ?string
            {
                return $this->store->get($key);
            }

            #[\Override]
            public function put(string $key, string $value, ?int $lifeSeconds = null): void
            {
                $this->store->put($key, $value, $lifeSeconds);
            }

            #[\Override]
            public function take(string $key): ?string
            {
                return $this->store->get($key);
            }
        };
        $contract = new class ('contract') extends ZitadelTokenStoreContract {
            public ZitadelTokenStoreInterface $part;

            #[\Override]
            protected function createStore(): ZitadelTokenStoreInterface
            {
                return $this->part;
            }
        };
        $contract->part = $store;

        $this->expectException(AssertionFailedError::class);
        $contract->testKeepsAValueUntilItIsTaken();
    }

    public function testTheCacheContractRefusesACacheThatAddsAKeyTwice(): void
    {
        $cache = new class (new ZitadelMemoryCache()) implements ZitadelCacheInterface {
            public function __construct(private ZitadelCacheInterface $cache) {}

            #[\Override]
            public function get(string $key): ?string
            {
                return $this->cache->get($key);
            }

            #[\Override]
            public function put(string $key, string $value, int $lifeSeconds): void
            {
                $this->cache->put($key, $value, $lifeSeconds);
            }

            #[\Override]
            public function addIfAbsent(string $key, int $lifeSeconds): bool
            {
                return true;
            }

            #[\Override]
            public function addWithinLimit(string $key, int $lifeSeconds, ZitadelQuota $quota): ZitadelAddOutcome
            {
                return $this->cache->addWithinLimit($key, $lifeSeconds, $quota);
            }
        };
        $contract = new class ('contract') extends ZitadelCacheContract {
            public ZitadelCacheInterface $part;

            #[\Override]
            protected function createCache(): ZitadelCacheInterface
            {
                return $this->part;
            }
        };
        $contract->part = $cache;

        $this->expectException(AssertionFailedError::class);
        $contract->testAddsAKeyOnce();
    }

    public function testTheGuardContractRefusesAGuardThatPassesWithoutCredentials(): void
    {
        $guard = new class implements ZitadelGuardInterface {
            #[\Override]
            public function decide(ServerRequestInterface $request): ZitadelProceed|ZitadelRedirect|ZitadelRefuse
            {
                return new ZitadelProceed();
            }
        };
        $contract = new class ('contract') extends ZitadelGuardContract {
            public ZitadelGuardInterface $part;

            #[\Override]
            protected function createGuard(): ZitadelGuardInterface
            {
                return $this->part;
            }

            #[\Override]
            protected function createRequest(): ServerRequestInterface
            {
                return new ServerRequest('GET', 'https://app.example.com/private');
            }
        };
        $contract->part = $guard;

        $this->expectException(AssertionFailedError::class);
        $contract->testStopsARequestWithoutCredentials();
    }

    /** @param list<mixed> $arguments */
    private static function holds(TestCase $contract, string $rule, array $arguments, bool $refused): void
    {
        $thrown = null;
        try {
            new \ReflectionMethod($contract, $rule)->invoke($contract, ...$arguments);
        } catch (ZitadelAuthException $e) {
            $thrown = $e;
        }
        if ($refused) {
            self::assertNotNull($thrown, $rule);
        } elseif ($thrown !== null) {
            throw $thrown;
        }
    }

    private static function signer(): ZitadelPemSigner
    {
        $key = openssl_pkey_new(['private_key_type' => OPENSSL_KEYTYPE_EC, 'curve_name' => 'prime256v1']);
        self::assertNotFalse($key);
        openssl_pkey_export($key, $pem);
        self::assertIsString($pem);

        return new ZitadelPemSigner(new ZitadelSecret($pem), 'ES256');
    }
}
