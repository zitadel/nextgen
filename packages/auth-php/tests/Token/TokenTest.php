<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Token;

use Nyholm\Psr7\Request;
use Nyholm\Psr7\Response;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\Attributes\TestWith;
use Psr\Http\Message\RequestInterface;
use Psr\Http\Message\ResponseInterface;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Credential\ZitadelRefreshToken;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Credential\ZitadelSecretCredential;
use Zitadel\Auth\Dialect\ZitadelV4Dialect;
use Zitadel\Auth\Dialect\ZitadelV5Dialect;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelLoginRequiredException;
use Zitadel\Auth\Failure\ZitadelRenewalRefusedException;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Grant\ZitadelTokenSet;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelProjectId;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Internal\Base64Url;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Jose\ZitadelPemSigner;
use Zitadel\Auth\Login\ZitadelLoginStartOptions;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Proof\ZitadelProofSenderInterface;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Testkit\ZitadelScriptedTransport;
use Zitadel\Auth\Tests\AuthTestCase;
use Zitadel\Auth\Tests\DpopKeys;
use Zitadel\Auth\Tests\DpopServer;
use Zitadel\Auth\Tests\HookedCache;
use Zitadel\Auth\Token\ZitadelAuthorizedClient;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

final class TokenTest extends AuthTestCase
{
    private const array AUDIENCE = [
        [
            'accepted' => true,
            'aud' => [
                '287456',
            ],
            'dialect' => 'v4',
            'name' => 'v4 with a project',
            'project' => '287456',
            'resource' => 'https://payroll.example.com',
        ],
        [
            'accepted' => false,
            'aud' => [
                'https://payroll.example.com',
            ],
            'dialect' => 'v4',
            'name' => 'v4 with a project, only the resource',
            'project' => '287456',
            'resource' => 'https://payroll.example.com',
        ],
        [
            'accepted' => true,
            'aud' => [
                'https://payroll.example.com',
            ],
            'dialect' => 'v4',
            'name' => 'v4 without a project',
            'resource' => 'https://payroll.example.com',
        ],
        [
            'accepted' => false,
            'aud' => [
                '287456',
            ],
            'dialect' => 'v4',
            'name' => 'v4 without a project, another audience',
            'resource' => 'https://payroll.example.com',
        ],
        [
            'accepted' => false,
            'aud' => [
                '287456',
            ],
            'dialect' => 'v5',
            'name' => 'v5 ignores the project',
            'project' => '287456',
            'resource' => 'https://payroll.example.com',
        ],
        [
            'accepted' => false,
            'aud' => [
                'https://payroll.example.com/',
            ],
            'dialect' => 'v5',
            'name' => 'a slash is another address',
            'resource' => 'https://payroll.example.com',
        ],
    ];

    private const string PAYROLL = 'https://payroll.example.com';

    #[DataProvider('serviceTokensAreCachedUntilTheyExpireCases')]
    public function testServiceTokensAreCachedUntilTheyExpire(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function serviceTokensAreCachedUntilTheyExpireCases(): iterable
    {
        yield 'the first token' => [static function (self $t): void {
            $t->issuer->answer('/token', ['access_token' => 'one', 'token_type' => 'Bearer', 'expires_in' => 100]);
            self::assertSame('one', $t->auth()->serviceTokens()->token()->reveal());
        }];
        yield 'kept before it expires' => [static function (self $t): void {
            $t->issuer->answer('/token', ['access_token' => 'one', 'token_type' => 'Bearer', 'expires_in' => 100]);
            $source = $t->auth()->serviceTokens();
            $source->token();
            $t->issuer->answer('/token', ['access_token' => 'two', 'token_type' => 'Bearer', 'expires_in' => 100]);
            $t->clock->advance(69);
            self::assertSame('one', $source->token()->reveal());
        }];
        yield 'shared through the cache' => [static function (self $t): void {
            $t->issuer->answer('/token', ['access_token' => 'one', 'token_type' => 'Bearer', 'expires_in' => 100]);
            $source = $t->auth()->serviceTokens();
            $source->token();
            $t->issuer->answer('/token', ['access_token' => 'two', 'token_type' => 'Bearer', 'expires_in' => 100]);
            $t->clock->advance(69);
            self::assertSame('one', $t->auth()->serviceTokens()->token()->reveal());
        }];
        yield 'renewed shortly before it expires' => [static function (self $t): void {
            $t->issuer->answer('/token', ['access_token' => 'one', 'token_type' => 'Bearer', 'expires_in' => 100]);
            $source = $t->auth()->serviceTokens();
            $source->token();
            $t->issuer->answer('/token', ['access_token' => 'two', 'token_type' => 'Bearer', 'expires_in' => 100]);
            $t->clock->advance(70);
            self::assertSame('two', $source->token()->reveal());
        }];
    }

    public function testHasTheFormAndTheKeyThatAllLibrariesShare(): void
    {
        $this->issuer->answer('/token', ['access_token' => 'one', 'token_type' => 'Bearer', 'expires_in' => 100]);
        $expires = gmdate('Y-m-d\TH:i:s\Z', $this->clock->now()->getTimestamp() + 100);

        $this->auth()->serviceTokens()->token();

        $held = $this->cache->get('zitadel:token:' . Base64Url::encode(hash('sha256', $this->issuer->issuer->value . "\n" . self::CLIENT . "\0\0", true)));
        $sealer = new ZitadelSealer([new ZitadelSecret(str_repeat('k', 32))]);
        self::assertSame(
            ['Token' => 'one', 'Expires' => $expires],
            Json::object($sealer->open('service-token', $held ?? '')),
        );
    }

    public function testKeepsTheCachedTokenOfEachIssuerApart(): void
    {
        $other = $this->otherIssuer();
        $this->issuer->answer('/token', ['access_token' => 'one', 'token_type' => 'Bearer', 'expires_in' => 100]);
        $other->answer('/token', ['access_token' => 'two', 'token_type' => 'Bearer', 'expires_in' => 100]);
        $this->auth()->serviceTokens()->token();

        self::assertSame('two', $this->authOf($other)->serviceTokens()->token()->reveal());
        self::assertSame('one', $this->auth()->serviceTokens()->token()->reveal());
    }

    #[TestWith([29, 'one'], 'within 30 seconds')]
    #[TestWith([30, 'two'], 'after 30 seconds')]
    public function testAServiceTokenWithoutALifetimeIsKeptForAMoment(int $later, string $expected): void
    {
        $this->issuer->answer('/token', ['access_token' => 'one', 'token_type' => 'Bearer']);
        $source = $this->auth()->serviceTokens();
        $source->token();
        $this->issuer->answer('/token', ['access_token' => 'two', 'token_type' => 'Bearer']);
        $this->clock->advance($later);

        self::assertSame($expected, $source->token()->reveal());
    }

    #[DataProvider('accessTokenForAnotherAPICases')]
    public function testAccessTokenForAnotherAPI(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function accessTokenForAnotherAPICases(): iterable
    {
        yield 'without a refresh token' => [static function (self $t): void {
            $auth = $t->auth();
            $api = new ZitadelResourceUrl(self::PAYROLL);
            $session = $t->logInFor($auth, [self::PAYROLL]);
            $t->expectException(ZitadelLoginRequiredException::class);
            $auth->tokens->accessTokenFor($session->withTokens(new ZitadelTokenSet($session->tokens->accessToken)), $api);
        }];
        yield 'with an unknown refresh token' => [static function (self $t): void {
            $auth = $t->auth();
            $api = new ZitadelResourceUrl(self::PAYROLL);
            $session = $t->logInFor($auth, [self::PAYROLL]);
            $t->issuer->answer('/token', ['error' => 'invalid_grant'], 400);
            $t->expectException(ZitadelRenewalRefusedException::class);
            $auth->tokens->accessTokenFor($session, $api);
        }];
        yield 'a token that is held' => [static function (self $t): void {
            $auth = $t->auth();
            $api = new ZitadelResourceUrl(self::PAYROLL);
            $session = $t->logInFor($auth, [self::PAYROLL]);
            $held = $session->withResourceTokens($api, new ZitadelTokenSet(new ZitadelAccessToken('payroll'), $t->clock->now()->getTimestamp() + 3600));
            self::assertSame('payroll', $auth->tokens->accessTokenFor($held, $api)->accessTokenFor($api)->reveal());
        }];
        yield 'counts the lookup of a renewal' => [static function (self $t): void {
            $auth = $t->auth();
            $api = new ZitadelResourceUrl(self::PAYROLL);
            $t->issuer->answer('/token', ['access_token' => 'for-api', 'token_type' => 'Bearer', 'expires_in' => 300]);
            $again = $t->logInFor($t->auth(), [self::PAYROLL]);
            $counts = $t->lookups(static function () use ($auth, $again, $api): void {
                $auth->tokens->accessTokenFor($again, $api);
                $auth->tokens->accessTokenFor($again, $api);
            });
            self::assertGreaterThanOrEqual(1, $counts['renewal:miss'] ?? 0);
            self::assertSame(1, $counts['renewal:hit'] ?? null);
        }];
    }

    /** @param array<string, mixed>|null $claims */
    #[DataProvider('audiences')]
    public function testAccessTokenForChecksTheAudienceOfANewToken(?string $project, ?array $claims, bool $refused): void
    {
        $auth = $this->auth();
        $session = $this->logInFor($auth, [self::PAYROLL], $project);
        $token = $claims === null ? 'opaque-token' : $this->issuer->sign($claims, $this->clock->now()->getTimestamp());
        $this->issuer->answer('/token', ['access_token' => $token, 'refresh_token' => 'rotated', 'token_type' => 'Bearer', 'expires_in' => 300]);
        $api = new ZitadelResourceUrl(self::PAYROLL);
        // The second call answers from the renewal cache and must check the token again.
        foreach ([1, 2] as $call) {
            try {
                $next = $auth->tokens->accessTokenFor($session, $api);
                self::assertFalse($refused);
                self::assertSame(self::PAYROLL, $this->issuer->lastForm()['resource'] ?? null);
                self::assertSame($token, $next->accessTokenFor($api)->reveal());
                self::assertSame('rotated', $next->tokens->refreshToken?->reveal());
                // ZITADEL v4 cancels the old access token of the login at once.
                self::assertSame($token, $auth->tokens->session($next)->token()->reveal());
                self::assertSame($next, $auth->tokens->accessTokenFor($next, $api));
            } catch (ZitadelTokenInvalidException $e) {
                self::assertTrue($refused);
                self::assertSame('rotated', $e->session?->tokens->refreshToken?->reveal());
                self::assertNull($e->session->resources[self::PAYROLL]);
                self::assertSame($token, $e->session->tokens->accessToken->reveal());
            }
        }
    }

    /** @return iterable<string, array{?string, ?array<string, mixed>, bool}> */
    public static function audiences(): iterable
    {
        yield 'resource' => [null, ['aud' => [self::PAYROLL]], false];
        yield 'other resource' => [null, ['aud' => 'https://other.example.com'], true];
        yield 'no audience' => [null, ['sub' => 'ada'], true];
        yield 'project' => ['287456', ['aud' => ['287456']], false];
        yield 'other project' => ['287456', ['aud' => [self::PAYROLL, '1']], true];
        yield 'opaque' => [null, null, false];
    }

    #[DataProvider('unasked')]
    public function testRefusesAResourceThatTheLoginDidNotAskFor(string $resource): void
    {
        $auth = $this->auth();
        $session = $this->logInFor($auth, [self::PAYROLL]);
        $sent = count($this->issuer->requests);
        try {
            $auth->tokens->accessTokenFor($session, new ZitadelResourceUrl($resource));
            self::fail('A token was given.');
        } catch (ZitadelConfigInvalidException) {
        }

        self::assertCount($sent, $this->issuer->requests);
    }

    /** @return iterable<string, array{string}> */
    public static function unasked(): iterable
    {
        yield 'another host' => ['https://other.example.com'];
        yield 'another path' => [self::PAYROLL . '/'];
    }

    #[DataProvider('assertionAndRevokeCases')]
    public function testAssertsAndRevokes(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function assertionAndRevokeCases(): iterable
    {
        yield 'revoke sends the token' => [static function (self $t): void {
            $t->auth()->tokens->revoke(new ZitadelRefreshToken('r'));
            self::assertSame('r', $t->issuer->lastForm()['token'] ?? null);
        }];
        yield 'revoke names an access token' => [static function (self $t): void {
            $t->auth()->tokens->revoke(new ZitadelAccessToken('a'));
            self::assertSame('access_token', $t->issuer->lastForm()['token_type_hint'] ?? null);
        }];
        yield 'a service of the application needs no credential' => [static function (self $t): void {
            $t->issuer->answer('/token', ['access_token' => 'a', 'token_type' => 'Bearer']);
            $t->auth()->tokens->service(projects: [new ZitadelProjectId('42')])->token();
            self::assertSame('urn:zitadel:iam:user:resourceowner urn:zitadel:iam:org:projects:roles urn:zitadel:iam:org:project:id:42:aud', $t->issuer->lastForm()['scope'] ?? null);
        }];
        yield 'the token of a credential is not cached' => [static function (self $t): void {
            $tokens = $t->auth()->tokens;
            $credential = new ZitadelSecretCredential(new ZitadelClientId('job'), new ZitadelSecret('s'));
            $t->issuer->answer('/token', ['access_token' => 'a', 'token_type' => 'Bearer', 'expires_in' => 100]);
            $tokens->service($credential)->token();
            $t->issuer->answer('/token', ['access_token' => 'b', 'token_type' => 'Bearer', 'expires_in' => 100]);
            self::assertSame('b', $tokens->service($credential)->token()->reveal());
        }];
        yield 'a service with its credential' => [static function (self $t): void {
            $tokens = $t->auth()->tokens;
            $t->issuer->answer('/token', ['access_token' => 'a', 'token_type' => 'Bearer']);
            $credential = new ZitadelSecretCredential(new ZitadelClientId('job'), new ZitadelSecret('s'));
            self::assertSame('a', $tokens->service($credential)->token()->reveal());
        }];
        yield 'a service with an assertion' => [static function (self $t): void {
            $tokens = $t->auth()->tokens;
            $t->issuer->answer('/token', ['access_token' => 'a', 'token_type' => 'Bearer']);
            self::assertSame('a', $tokens->assertion('svc', $t->issuer->signer)->token()->reveal());
            self::assertSame('urn:ietf:params:oauth:grant-type:jwt-bearer', $t->issuer->lastForm()['grant_type'] ?? null);
        }];
        yield 'an assertion with another key gets its own token' => [static function (self $t): void {
            $tokens = $t->auth()->tokens;
            $t->issuer->answer('/token', ['access_token' => 'a', 'token_type' => 'Bearer', 'expires_in' => 300]);
            $tokens->assertion('svc', $t->issuer->signer)->token();
            $t->issuer->answer('/token', ['access_token' => 'b', 'token_type' => 'Bearer', 'expires_in' => 300]);
            self::assertSame('b', $tokens->assertion('svc', DpopKeys::es256())->token()->reveal());
        }];
        yield 'an assertion without a subject' => [static function (self $t): void {
            $t->expectException(ZitadelConfigInvalidException::class);
            $t->auth()->tokens->assertion('', $t->issuer->signer);
        }];
        yield 'calls of a session are signed' => [static function (self $t): void {
            $proof = new class implements ZitadelProofSenderInterface {
                public function prove(RequestInterface $request, ?ZitadelAccessToken $token, ?string $nonce = null): RequestInterface
                {
                    return $request->withHeader('Proof', 'yes');
                }
            };
            $auth = $t->auth(new ZitadelAuthOptions(clock: $t->clock, proofSender: $proof, dialect: new ZitadelV4Dialect()));
            $inner = new ZitadelScriptedTransport(static fn(): Response => new Response());
            $session = $t->logIn($auth)->session;
            $t->issuer->answer('/token', ['access_token' => 'a', 'token_type' => 'Bearer']);
            $source = $auth->tokens->session($session);
            new ZitadelAuthorizedClient($inner, $source, ['https://api.test'])->sendRequest(new Request('GET', 'https://api.test/x'));
            self::assertSame(['yes'], array_map(static fn(RequestInterface $r): string => $r->getHeaderLine('Proof'), $inner->requests));
        }];
        yield 'calls of a service are signed' => [static function (self $t): void {
            $proof = new class implements ZitadelProofSenderInterface {
                public function prove(RequestInterface $request, ?ZitadelAccessToken $token, ?string $nonce = null): RequestInterface
                {
                    return $request->withHeader('Proof', 'yes');
                }
            };
            $auth = $t->auth(new ZitadelAuthOptions(clock: $t->clock, proofSender: $proof, dialect: new ZitadelV4Dialect()));
            $inner = new ZitadelScriptedTransport(static fn(): Response => new Response());
            $session = $t->logIn($auth)->session;
            $t->issuer->answer('/token', ['access_token' => 'a', 'token_type' => 'Bearer']);
            $source = $auth->serviceTokens();
            new ZitadelAuthorizedClient($inner, $source, ['https://api.test'])->sendRequest(new Request('GET', 'https://api.test/x'));
            self::assertSame(['yes'], array_map(static fn(RequestInterface $r): string => $r->getHeaderLine('Proof'), $inner->requests));
        }];
    }

    public function testOnlyZitadelV4NamesTheProjectAndReplacesTheAccessToken(): void
    {
        $auth = $this->auth(new ZitadelAuthOptions(clock: $this->clock, dialect: new ZitadelV5Dialect()));
        $session = $this->logInFor($auth, [self::PAYROLL], '287456');
        $jwt = $this->issuer->sign(['aud' => [self::PAYROLL]], $this->clock->now()->getTimestamp());
        $this->issuer->answer('/token', ['access_token' => $jwt, 'token_type' => 'Bearer', 'expires_in' => 300]);
        $api = new ZitadelResourceUrl(self::PAYROLL);

        $renewed = $auth->tokens->accessTokenFor($session, $api);

        self::assertSame($session->tokens->accessToken->reveal(), $renewed->tokens->accessToken->reveal());
        self::assertSame($jwt, $renewed->accessTokenFor($api)->reveal());
    }

    #[DataProvider('vectorAudiences')]
    public function testResourceVectorAudiences(mixed $case): void
    {
        $case = Json::map($case) ?? [];
        $project = null;
        if (isset($case['project'])) {
            $project = is_string($case['project']) ? $case['project'] : throw new \RuntimeException('project must be a string');
        }
        $resource = is_string($case['resource']) ? $case['resource'] : throw new \RuntimeException('resource must be a string');
        $auth = $this->auth($case['dialect'] === 'v5' ? new ZitadelAuthOptions(clock: $this->clock, dialect: new ZitadelV5Dialect()) : null);
        $session = $this->logInFor($auth, [$resource], $project);
        $before = $session->tokens->accessToken->reveal();
        $jwt = $this->issuer->sign(['aud' => $case['aud']], $this->clock->now()->getTimestamp());
        $this->issuer->answer('/token', ['access_token' => $jwt, 'token_type' => 'Bearer', 'refresh_token' => 'rotated', 'expires_in' => 300]);
        $accepted = true;
        try {
            $auth->tokens->accessTokenFor($session, new ZitadelResourceUrl($resource));
        } catch (ZitadelTokenInvalidException $e) {
            $accepted = false;
            if ($case['dialect'] === 'v5') {
                self::assertSame('rotated', $e->session?->tokens->refreshToken?->reveal());
                self::assertSame($before, $e->session->tokens->accessToken->reveal());
            }
        }

        self::assertSame($case['accepted'], $accepted);
    }

    /** @return iterable<string, array{mixed}> */
    public static function vectorAudiences(): iterable
    {
        foreach (self::AUDIENCE as $case) {
            yield $case['name'] => [$case];
        }
    }

    #[DataProvider('withoutAGrant')]
    public function testAResourceWithoutAGrantOnNextgenNeedsALogin(bool $nextgen, string $refusal, string $class, ?string $login): void
    {
        $auth = $this->auth($nextgen ? new ZitadelAuthOptions(clock: $this->clock, dialect: new ZitadelV5Dialect()) : null);
        $resource = self::PAYROLL . '/a?b=1';
        $session = $this->logInFor($auth, ['https://api.test', $resource]);
        $this->issuer->answer('/token', ['error' => $refusal], 400);

        try {
            $auth->tokens->accessTokenFor($session, new ZitadelResourceUrl($resource));
            self::fail('A token was given.');
        } catch (ZitadelLoginRequiredException|ZitadelServerRefusedException $e) {
            self::assertSame($class, $e::class);
            self::assertSame($login, $e instanceof ZitadelLoginRequiredException ? $e->loginUrl?->toString() : null);
        }
    }

    public function testAConsentRequiredKeepsItsLinkAndCause(): void
    {
        $auth = $this->auth();
        $resource = self::PAYROLL . '/a?b=1';
        $session = $this->logInFor($auth, ['https://api.test', $resource]);
        $this->issuer->answer('/token', [
            'error' => 'consent_required',
            'consent_url' => 'https://id.example.com/consent?id=1',
            'cause' => 'scope',
        ], 400);

        try {
            $auth->tokens->accessTokenFor($session, new ZitadelResourceUrl($resource));
            self::fail('A token was given.');
        } catch (ZitadelServerRefusedException $e) {
            self::assertSame('https://id.example.com/consent?id=1', $e->consentUrl);
            self::assertSame('scope', $e->consentCause);
        }
    }

    /** @return iterable<string, array{bool, string, class-string, ?string}> */
    public static function withoutAGrant(): iterable
    {
        yield 'no grant on nextgen' => [true, 'invalid_target', ZitadelLoginRequiredException::class, '/auth/login?resource=https%3A%2F%2Fpayroll.example.com%2Fa%3Fb%3D1'];
        yield 'another refusal on nextgen' => [true, 'invalid_scope', ZitadelServerRefusedException::class, null];
        yield 'no grant elsewhere' => [false, 'invalid_target', ZitadelServerRefusedException::class, null];
    }

    /** @param list<string> $resources */
    private function logInFor(ZitadelAuth $auth, array $resources, ?string $project = null): ZitadelUserSession
    {
        $projects = $project === null ? [] : [$resources[0] => new ZitadelProjectId($project)];
        $options = new ZitadelLoginStartOptions(
            resources: array_map(static fn(string $r): ZitadelResourceUrl => new ZitadelResourceUrl($r), $resources),
            projects: $projects,
        );

        return $this->logIn($auth, options: $options)->session;
    }

    public function testBoundTokensAreNotSharedBetweenKeys(): void
    {
        $count = 0;
        $server = new DpopServer(static function () use (&$count): ResponseInterface {
            ++$count;

            return DpopServer::json(['access_token' => 't' . $count, 'token_type' => 'DPoP', 'expires_in' => 100]);
        });
        $auth = fn(ZitadelPemSigner $key): ZitadelAuth => new ZitadelAuth(
            $this->config(),
            ZitadelHttpClient::from($server, $this->factory),
            $this->cache,
            new ZitadelAuthOptions(clock: $this->clock, serverMetadata: DpopServer::metadata($this->issuer->issuer), dpop: $key, dialect: new ZitadelV4Dialect()),
        );
        $key = DpopKeys::es256();

        $tokens = array_map(
            static fn(ZitadelPemSigner $signer): string => $auth($signer)->serviceTokens()->token()->reveal(),
            [$key, $key, DpopKeys::es256()],
        );
        self::assertSame(['t1', 't1', 't2'], $tokens);
    }

    public function testAnUnboundTokenIsNotSharedWithABoundClient(): void
    {
        $count = 0;
        $server = new DpopServer(static function () use (&$count): ResponseInterface {
            ++$count;

            return DpopServer::json(['access_token' => 't' . $count, 'token_type' => $count === 1 ? 'Bearer' : 'DPoP', 'expires_in' => 100]);
        });
        $auth = fn(?ZitadelPemSigner $key = null): ZitadelAuth => new ZitadelAuth(
            $this->config(),
            ZitadelHttpClient::from($server, $this->factory),
            $this->cache,
            new ZitadelAuthOptions(clock: $this->clock, serverMetadata: DpopServer::metadata($this->issuer->issuer), dpop: $key, dialect: new ZitadelV4Dialect()),
        );
        $key = DpopKeys::es256();

        $tokens = [
            $auth()->serviceTokens()->token()->reveal(),
            $auth($key)->serviceTokens()->token()->reveal(),
            $auth()->serviceTokens()->token()->reveal(),
        ];
        self::assertSame(['t1', 't2', 't1'], $tokens);
    }

    private function hooked(): HookedCache
    {
        return new HookedCache($this->cache);
    }

    private function authWith(HookedCache $cache, ?ZitadelFixedClock $clock = null): ZitadelAuth
    {
        return new ZitadelAuth($this->config(), $this->http(), $cache, new ZitadelAuthOptions(clock: $clock ?? $this->clock, dialect: new ZitadelV4Dialect()));
    }

    #[\Override]
    protected function auth(?ZitadelAuthOptions $options = null): ZitadelAuth
    {
        return parent::auth($options ?? new ZitadelAuthOptions(clock: $this->clock, dialect: new ZitadelV4Dialect()));
    }

    private function answers(string $token): void
    {
        $this->issuer->answer('/token', ['access_token' => $token, 'token_type' => 'Bearer', 'expires_in' => 3600]);
    }

    public function testLeavesTheSourceAndTheCache(): void
    {
        $cache = $this->hooked();
        $auth = $this->authWith($cache);
        $source = $auth->serviceTokens();
        $this->answers('at-1');
        $first = $source->token();
        $auth->tokens->revoke(new ZitadelAccessToken('other'));
        self::assertSame('at-1', $this->authWith($cache, clone $this->clock)->serviceTokens()->token()->reveal());
        $auth->tokens->revoke($first);
        $this->answers('at-2');
        self::assertSame('at-2', $this->authWith($cache, clone $this->clock)->serviceTokens()->token()->reveal());
        self::assertSame('at-2', $source->token()->reveal());
    }

    public function testIsRevokedAtTheServerThoughTheCacheFails(): void
    {
        $cache = $this->hooked();
        $auth = $this->authWith($cache);
        $this->answers('at-1');
        $first = $auth->serviceTokens()->token();
        $cache->broken = true;
        $auth->tokens->revoke($first);
        self::assertSame('at-1', $this->issuer->lastForm()['token'] ?? null);
    }

    public function testDoesNotStayInTheCacheWhenRevokedWhileStored(): void
    {
        $cache = $this->hooked();
        $auth = $this->authWith($cache);
        $this->answers('at-1');
        $stored = '';
        $cache->beforePut = static function (string $key) use ($auth, &$stored): void {
            $stored = $key;
            $auth->tokens->revoke(new ZitadelAccessToken('at-1'));
        };
        $auth->serviceTokens()->token();
        self::assertSame('', $cache->get($stored));
    }
}
