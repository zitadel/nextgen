<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests;

use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Failure\ZitadelErrorCode;

/**
 * The public names and the shared values the package must hold, kept as literal data.
 */
final class ParityTest extends TestCase
{
    private const array SPECS = [
        'api_introspect',
        'api_local',
        'assertion_token',
        'back_channel_logout',
        'client_document',
        'cookie_renewal',
        'cookie_session',
        'dependency_injection',
        'discovery',
        'guard',
        'hosted_session',
        'http_signature',
        'issuer',
        'login',
        'logout',
        'loopback',
        'mcp_client',
        'mcp_server',
        'middleware',
        'own_transport',
        'permission',
        'problem_details',
        'refresh',
        'resource_token',
        'revoke',
        'server_refusal',
        'service_token',
        'signed_credential',
        'step_up',
        'stored_session',
        'team_login',
        'team_switch',
        'webhook',
    ];

    private const array SETTINGS = [
        'issuer',
        'clientId',
        'clientSecret',
        'redirectUrl',
        'secrets',
        'lifetime',
        'scopes',
        'defaultReturnTo',
        'leeway',
        'timeout',
        'mfaAcrValues',
        'projectId',
        'projectSecret',
        'loginPath',
        'signIn',
        'trustForwardedHeaders',
        'proxyTimeout',
    ];

    private const array ERROR_CODES = [
        'assurance_required',
        'callback_invalid',
        'config_invalid',
        'credential_failed',
        'issuer_mismatch',
        'issuer_not_allowed',
        'login_refused',
        'login_required',
        'permission_missing',
        'proof_invalid',
        'proof_limit_reached',
        'proof_repeated',
        'renewal_refused',
        'server_refused',
        'server_unavailable',
        'session_too_large',
        'store_unavailable',
        'token_expired',
        'token_invalid',
        'try_again',
        'webhook_invalid',
    ];

    private const array PUBLIC_NAMES = [
        'auth' => [
            'ZitadelAuth',
            'ZitadelAuthOptions',
        ],
        'authorize' => [
            'ZitadelAssurance',
            'ZitadelAssuranceStep',
            'ZitadelAuthorizeAnswer',
            'ZitadelAuthorizeRequest',
            'ZitadelAuthorizeStepInterface',
            'ZitadelIssuerStep',
            'ZitadelPkceStep',
            'ZitadelResourceStep',
            'ZitadelStateStep',
        ],
        'authzen' => [
            'ZitadelAuthZenDecider',
            'ZitadelCelSubset',
            'ZitadelCoazEvaluation',
            'ZitadelCoazEvaluatorInterface',
            'ZitadelCoazResource',
            'ZitadelEntity',
            'ZitadelEvaluation',
            'ZitadelExpressionEvaluatorInterface',
            'ZitadelIdEncoding',
        ],
        'client' => [
            'ZitadelClientDocument',
            'ZitadelClientDocumentHandler',
            'ZitadelClientInfo',
            'ZitadelFixedRegistration',
            'ZitadelMcpClient',
            'ZitadelMemoryTokenStore',
            'ZitadelRegisteredClient',
            'ZitadelRegistrationInterface',
            'ZitadelTokenStoreInterface',
        ],
        'config' => [
            'ZitadelAuthConfig',
            'ZitadelLifetime',
            'ZitadelSignInOptions',
        ],
        'credential' => [
            'ZitadelAccessToken',
            'ZitadelCredentialInterface',
            'ZitadelIdToken',
            'ZitadelPublicCredential',
            'ZitadelRefreshToken',
            'ZitadelSealer',
            'ZitadelSecret',
            'ZitadelSecretCredential',
            'ZitadelSignedCredential',
            'ZitadelTokenRequest',
        ],
        'dialect' => [
            'ZitadelDialectInterface',
            'ZitadelExpectation',
            'ZitadelPrincipal',
            'ZitadelPrincipalKind',
            'ZitadelTokenVerifierInterface',
            'ZitadelV4Dialect',
            'ZitadelV5Dialect',
        ],
        'failure' => [
            'ZitadelAssuranceRequiredException',
            'ZitadelAuthException',
            'ZitadelAuthExceptionInterface',
            'ZitadelCallbackInvalidException',
            'ZitadelChallenge',
            'ZitadelConfigInvalidException',
            'ZitadelCredentialFailedException',
            'ZitadelErrorCode',
            'ZitadelIssuerMismatchException',
            'ZitadelIssuerNotAllowedException',
            'ZitadelLoginRefusedException',
            'ZitadelLoginRequiredException',
            'ZitadelPermissionMissingException',
            'ZitadelProblem',
            'ZitadelProofInvalidException',
            'ZitadelProofLimitReachedException',
            'ZitadelProofRepeatedException',
            'ZitadelRenewalRefusedException',
            'ZitadelServerRefusedException',
            'ZitadelServerUnavailableException',
            'ZitadelSessionTooLargeException',
            'ZitadelStoreUnavailableException',
            'ZitadelTemporaryException',
            'ZitadelTokenExpiredException',
            'ZitadelTokenInvalidException',
            'ZitadelTryAgainException',
            'ZitadelWebhookInvalidException',
        ],
        'grant' => [
            'ZitadelAssertionGrant',
            'ZitadelCodeGrant',
            'ZitadelGrantInterface',
            'ZitadelRefreshGrant',
            'ZitadelRevocation',
            'ZitadelServiceGrant',
            'ZitadelTokenClient',
            'ZitadelTokenRenewer',
            'ZitadelTokenSet',
        ],
        'guard' => [
            'ZitadelActorGuard',
            'ZitadelAllGuards',
            'ZitadelAssuranceGuard',
            'ZitadelGuardInterface',
            'ZitadelGuardMiddleware',
            'ZitadelGuards',
            'ZitadelLoginGuard',
            'ZitadelPermissionGuard',
            'ZitadelProceed',
            'ZitadelRefuse',
            'ZitadelRejectGuard',
            'ZitadelSignedOutGuard',
        ],
        'identifier' => [
            'ZitadelAudience',
            'ZitadelClientId',
            'ZitadelIdpId',
            'ZitadelIssuer',
            'ZitadelKeyId',
            'ZitadelProjectId',
            'ZitadelResourceUrl',
            'ZitadelRole',
            'ZitadelScope',
            'ZitadelServerSessionId',
            'ZitadelSessionId',
            'ZitadelTeamId',
            'ZitadelUserId',
        ],
        'jose' => [
            'ZitadelAlgorithmInterface',
            'ZitadelClaims',
            'ZitadelDecrypterInterface',
            'ZitadelJwt',
            'ZitadelKeyFileSigner',
            'ZitadelKeySet',
            'ZitadelPemDecrypter',
            'ZitadelPemSigner',
            'ZitadelPublicKey',
            'ZitadelSignerInterface',
            'ZitadelStandardAlgorithms',
            'ZitadelThumbprint',
        ],
        'laravel' => [
            'InteractsWithZitadel',
            'ZitadelCheckCommand',
            'ZitadelLaravelCache',
            'ZitadelLaravelLocker',
            'ZitadelLaravelSessionStore',
            'ZitadelMcpEndpointFactory',
            'ZitadelRequestAdapter',
            'ZitadelRequire',
            'ZitadelRouteController',
            'ZitadelServiceProvider',
            'ZitadelSessionGuard',
            'ZitadelSessionMiddleware',
            'ZitadelUser',
            'ZitadelUserResolverInterface',
        ],
        'login' => [
            'ZitadelAttemptCookie',
            'ZitadelLogin',
            'ZitadelLoginAttempt',
            'ZitadelLoginHookInterface',
            'ZitadelLoginResult',
            'ZitadelLoginStartOptions',
            'ZitadelLoopbackLogin',
            'ZitadelPrompt',
            'ZitadelRedirect',
            'ZitadelReturnTo',
        ],
        'logout' => [
            'ZitadelBackChannelReceiver',
            'ZitadelLogout',
            'ZitadelLogoutReceiverInterface',
            'ZitadelLogoutStartOptions',
            'ZitadelLogoutTarget',
        ],
        'metadata' => [
            'ZitadelDiscovery',
            'ZitadelServerMetadata',
        ],
        'middleware' => [
            'ZitadelRouteHandler',
            'ZitadelSessionMiddleware',
        ],
        'permission' => [
            'ZitadelAction',
            'ZitadelAnswer',
            'ZitadelDeciderInterface',
            'ZitadelObjectRef',
            'ZitadelQuestion',
            'ZitadelRoleDecider',
            'ZitadelScopeDecider',
        ],
        'policy' => [
            'ZitadelLoginRule',
            'ZitadelMcpEndpoint',
            'ZitadelPolicy',
            'ZitadelProof',
            'ZitadelServerCard',
            'ZitadelTeamRule',
            'ZitadelUrlAnswer',
            'ZitadelUrlQuestion',
        ],
        'port' => [
            'ZitadelAddOutcome',
            'ZitadelCacheInterface',
            'ZitadelFileLocker',
            'ZitadelHttpClient',
            'ZitadelLockerInterface',
            'ZitadelMemoryCache',
            'ZitadelPdoCache',
            'ZitadelQuota',
            'ZitadelRedisCache',
            'ZitadelServices',
        ],
        'proof' => [
            'ZitadelDPoPChecker',
            'ZitadelDPoPSender',
            'ZitadelHttpSignatureChecker',
            'ZitadelHttpSignatureSender',
            'ZitadelProofCheckerInterface',
            'ZitadelProofSenderInterface',
            'ZitadelReplayGuard',
        ],
        'proxy' => [
            'ZitadelHostedProxy',
            'ZitadelProxyHeaders',
        ],
        'resource' => [
            'ZitadelLocalVerifier',
            'ZitadelProtectedResource',
            'ZitadelRemoteVerifier',
            'ZitadelResourceDocument',
            'ZitadelVerifiers',
        ],
        'session' => [
            'ZitadelCookie',
            'ZitadelCookieSession',
            'ZitadelHostedSession',
            'ZitadelMe',
            'ZitadelMemoryStore',
            'ZitadelSessionIndexInterface',
            'ZitadelSessions',
            'ZitadelStoredSession',
            'ZitadelUserSession',
            'ZitadelUserSessionRecord',
            'ZitadelUserSessionSourceInterface',
            'ZitadelUserSessionStoreInterface',
        ],
        'symfony' => [
            'InteractsWithZitadel',
            'ZitadelAccessDeniedHandler',
            'ZitadelAuthFactory',
            'ZitadelBearerAuthenticator',
            'ZitadelBundle',
            'ZitadelCheckCommand',
            'ZitadelLazyDecider',
            'ZitadelLogoutListener',
            'ZitadelMcpEndpointFactory',
            'ZitadelPermissions',
            'ZitadelPrincipalResolver',
            'ZitadelRequestAdapter',
            'ZitadelResourceMetadataController',
            'ZitadelRouteController',
            'ZitadelServices',
            'ZitadelSessionAuthenticator',
            'ZitadelSessionListener',
            'ZitadelSymfonyCache',
            'ZitadelSymfonyLocker',
            'ZitadelSymfonySessionStore',
            'ZitadelToken',
            'ZitadelUser',
            'ZitadelUserFactory',
            'ZitadelUserFactoryInterface',
            'ZitadelVoter',
        ],
        'telemetry' => [
            'ZitadelAttributes',
        ],
        'testkit' => [
            'ZitadelAlgorithmContract',
            'ZitadelAuthorizeStepContract',
            'ZitadelCacheContract',
            'ZitadelClockContract',
            'ZitadelCredentialContract',
            'ZitadelDeciderContract',
            'ZitadelDecrypterContract',
            'ZitadelDialectContract',
            'ZitadelFakeIssuer',
            'ZitadelFakeUser',
            'ZitadelFixedClock',
            'ZitadelFixedRandom',
            'ZitadelGrantContract',
            'ZitadelGuardContract',
            'ZitadelLockerContract',
            'ZitadelLoginHookContract',
            'ZitadelLogoutReceiverContract',
            'ZitadelProofCheckerContract',
            'ZitadelProofSenderContract',
            'ZitadelRegistrationContract',
            'ZitadelScriptedTransport',
            'ZitadelSessionIndexContract',
            'ZitadelSignerContract',
            'ZitadelTokenSourceContract',
            'ZitadelTokenStoreContract',
            'ZitadelTokenVerifierContract',
            'ZitadelUserSessionSourceContract',
            'ZitadelUserSessionStoreContract',
        ],
        'token' => [
            'ZitadelAuthorizedClient',
            'ZitadelServiceTokenSource',
            'ZitadelTokenSourceInterface',
            'ZitadelTokens',
        ],
        'webhook' => [
            'ZitadelWebhookVerifier',
        ],
    ];

    private const array AREAS = ['' => 'auth', 'Laravel' => 'laravel', 'Symfony' => 'symfony'];

    public function testThePublicNamesAreThoseOfTheParityFile(): void
    {
        $names = [
            ...$this->names(__DIR__ . '/../src', ''),
            ...$this->names(__DIR__ . '/../laravel/src', 'Laravel'),
            ...$this->names(__DIR__ . '/../symfony/src', 'Symfony'),
        ];
        $found = [];
        foreach ($names as [$area, $name]) {
            $found[$area][] = $name;
        }
        ksort($found);
        foreach ($found as &$list) {
            sort($list);
        }

        self::assertSame($found, self::PUBLIC_NAMES, json_encode($found, JSON_THROW_ON_ERROR));
    }

    public function testHasTheSameErrorCodes(): void
    {
        $codes = array_column(ZitadelErrorCode::cases(), 'value');
        sort($codes);

        self::assertSame(self::ERROR_CODES, $codes);
    }

    public function testHasTheSameSettings(): void
    {
        $settings = array_map(
            static fn(\ReflectionProperty $p): string => strtolower($p->name),
            new \ReflectionClass(ZitadelAuthConfig::class)->getProperties(\ReflectionProperty::IS_PUBLIC),
        );
        // `mfaAcrValues` is an option in PHP, and the PSR-18 client holds the time limit.
        $settings[] = 'mfaacrvalues';
        $settings[] = 'timeout';
        $listed = array_map(strtolower(...), self::SETTINGS);
        sort($settings);
        sort($listed);

        self::assertSame($listed, $settings);
    }

    public function testEverySharedSpecExists(): void
    {
        $specs = [];
        foreach (new \RecursiveIteratorIterator(new \RecursiveDirectoryIterator(__DIR__ . '/../spec')) as $file) {
            if ($file instanceof \SplFileInfo && str_ends_with($file->getFilename(), 'Spec.php')) {
                $specs[] = strtolower(substr($file->getFilename(), 0, -8));
            }
        }
        $listed = array_map(
            static fn(string $name): string => str_replace('_', '', $name),
            self::SPECS,
        );

        self::assertSame([], array_values(array_diff($listed, $specs)));
    }

    /** @return list<array{string, string}> area and name */
    private function names(string $root, string $area): array
    {
        $names = [];
        foreach (new \RecursiveIteratorIterator(new \RecursiveDirectoryIterator($root)) as $file) {
            if (!$file instanceof \SplFileInfo || $file->getExtension() !== 'php') {
                continue;
            }
            $folder = trim(substr($file->getPath(), strlen($root)), '/');
            $top = explode('/', $folder)[0];
            if ($top === 'Internal') {
                continue;
            }
            // A file of functions has no class, so it names no public type.
            if (preg_match('/^(final |abstract |readonly )*(class|interface|enum|trait) /m', (string) file_get_contents($file->getPathname())) !== 1) {
                continue;
            }
            $key = $area !== '' ? $area : $top;
            $names[] = [self::AREAS[$key] ?? strtolower($key), $file->getBasename('.php')];
        }

        return $names;
    }
}
