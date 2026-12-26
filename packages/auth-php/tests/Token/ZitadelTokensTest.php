<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Token;

use Nyholm\Psr7\Request;
use Nyholm\Psr7\Response;
use PHPUnit\Framework\Attributes\DataProvider;
use Psr\Http\Message\RequestInterface;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Credential\ZitadelRefreshToken;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Credential\ZitadelSecretCredential;
use Zitadel\Auth\Dialect\ZitadelV5Dialect;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelLoginRequiredException;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelProjectId;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Login\ZitadelLoginStartOptions;
use Zitadel\Auth\Proof\ZitadelProofSenderInterface;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Testkit\ZitadelScriptedTransport;
use Zitadel\Auth\Tests\AuthTestCase;
use Zitadel\Auth\Tests\Vectors;
use Zitadel\Auth\Token\ZitadelAuthorizedClient;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

final class ZitadelTokensTest extends AuthTestCase
{
    public function testGetsATokenForOneApiAndKeepsTheNewRefreshToken(): void
    {
        $auth = $this->auth();
        $session = $this->logInFor($auth, ['https://api.test']);
        $this->issuer->answer('/token', ['access_token' => 'for-api', 'refresh_token' => 'refresh-2', 'token_type' => 'Bearer', 'expires_in' => 300]);
        $api = new ZitadelResourceUrl('https://api.test');
        $changed = $auth->tokens->accessTokenFor($session, $api);

        self::assertSame('https://api.test', $this->issuer->lastForm()['resource'] ?? null);
        self::assertSame('for-api', $changed->accessTokenFor($api)->reveal());
        self::assertSame('refresh-2', $changed->tokens->refreshToken?->reveal());
        // ZITADEL v4 cancels the old access token of the login at once.
        self::assertSame('for-api', $auth->tokens->session($changed)->token()->reveal());
        self::assertSame($changed, $auth->tokens->accessTokenFor($changed, $api));
    }

    public function testRefusesAnApiThatTheLoginDidNotAskFor(): void
    {
        $auth = $this->auth();
        $session = $this->logInFor($auth, ['https://api.test']);
        $sent = count($this->issuer->requests);

        try {
            $auth->tokens->accessTokenFor($session, new ZitadelResourceUrl('https://other.test'));
            self::fail('A token was given.');
        } catch (ZitadelConfigInvalidException) {
            self::assertCount($sent, $this->issuer->requests);
        }
    }

    /** @return iterable<string, array{string|list<string>, ?string, bool}> */
    public static function audiences(): iterable
    {
        yield 'the API' => ['https://api.test', null, true];
        yield 'a list with the API' => [['x', 'https://api.test'], null, true];
        yield 'another API' => ['https://other.test', null, false];
        yield 'the project' => ['287123', '287123', true];
        yield 'not the project' => ['https://api.test', '287123', false];
    }

    /** @param string|list<string> $aud */
    #[DataProvider('audiences')]
    public function testANewJwtMustNameTheApiOrItsProject(string|array $aud, ?string $project, bool $accepted): void
    {
        $auth = $this->auth();
        $session = $this->logInFor($auth, ['https://api.test'], $project);
        $jwt = $this->issuer->sign(['aud' => $aud], $this->clock->now()->getTimestamp());
        $this->issuer->answer('/token', ['access_token' => $jwt, 'refresh_token' => 'refresh-2', 'token_type' => 'Bearer', 'expires_in' => 300]);
        $api = new ZitadelResourceUrl('https://api.test');
        // The second call answers from the renewal cache and must check the token again.
        foreach ([1, 2] as $call) {
            try {
                self::assertSame($jwt, $auth->tokens->accessTokenFor($session, $api)->accessTokenFor($api)->reveal(), (string) $call);
                self::assertTrue($accepted);
            } catch (ZitadelTokenInvalidException $e) {
                self::assertFalse($accepted);
                self::assertSame('refresh-2', $e->session?->tokens->refreshToken?->reveal());
                self::assertNull($e->session->resources[$api->value]);
                // ZITADEL v4 cancels the old access token of the login at once.
                self::assertSame($jwt, $e->session->tokens->accessToken->reveal());
            }
        }
    }

    public function testOnlyVersion4ReplacesTheAccessTokenOfTheLogin(): void
    {
        $auth = $this->auth(new ZitadelAuthOptions(clock: $this->clock, dialect: new ZitadelV5Dialect()));
        $session = $this->logInFor($auth, ['https://api.test']);
        $jwt = $this->issuer->sign(['aud' => 'https://api.test'], $this->clock->now()->getTimestamp());
        $this->issuer->answer('/token', ['access_token' => $jwt, 'token_type' => 'Bearer', 'expires_in' => 300]);

        $renewed = $auth->tokens->accessTokenFor($session, new ZitadelResourceUrl('https://api.test'));

        self::assertSame($session->tokens->accessToken->reveal(), $renewed->tokens->accessToken->reveal());
    }

    public function testAsksForALoginWhenAnApiHasNoGrantOfItsOwn(): void
    {
        $auth = $this->auth(new ZitadelAuthOptions(clock: $this->clock, dialect: new ZitadelV5Dialect()));
        $session = $this->logInFor($auth, ['https://api.test', 'https://pay.test/a?b=1']);
        $this->issuer->answer('/token', ['error' => 'invalid_target'], 400);

        try {
            $auth->tokens->accessTokenFor($session, new ZitadelResourceUrl('https://pay.test/a?b=1'));
            self::fail('A token was given.');
        } catch (ZitadelLoginRequiredException $e) {
            self::assertSame('/auth/login?resource=https%3A%2F%2Fpay.test%2Fa%3Fb%3D1', $e->loginUrl?->toString());
        }
    }

    public function testVersion4PassesOnARefusedTarget(): void
    {
        $auth = $this->auth();
        $session = $this->logInFor($auth, ['https://api.test']);
        $this->issuer->answer('/token', ['error' => 'invalid_target'], 400);

        $this->expectException(ZitadelServerRefusedException::class);
        $auth->tokens->accessTokenFor($session, new ZitadelResourceUrl('https://api.test'));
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

    public function testRevokesAndGetsTokensForOtherClients(): void
    {
        $tokens = $this->auth()->tokens;
        $tokens->revoke(new ZitadelRefreshToken('r'));
        self::assertSame('r', $this->issuer->lastForm()['token'] ?? null);
        $this->issuer->answer('/token', ['access_token' => 'a', 'token_type' => 'Bearer']);
        $credential = new ZitadelSecretCredential(new ZitadelClientId('job'), new ZitadelSecret('s'));

        self::assertSame('a', $tokens->service($credential)->token()->reveal());
        self::assertSame('a', $tokens->assertion('svc', $this->issuer->signer)->token()->reveal());
        self::assertSame('urn:ietf:params:oauth:grant-type:jwt-bearer', $this->issuer->lastForm()['grant_type'] ?? null);
    }

    public function testCountsTheLookupOfARenewal(): void
    {
        $auth = $this->auth();
        $session = $this->logInFor($auth, ['https://api.test']);
        $this->issuer->answer('/token', ['access_token' => 'for-api', 'token_type' => 'Bearer', 'expires_in' => 300]);
        $api = new ZitadelResourceUrl('https://api.test');
        $counts = $this->lookups(static function () use ($auth, $session, $api): void {
            $auth->tokens->accessTokenFor($session, $api);
            $auth->tokens->accessTokenFor($session, $api);
        });

        self::assertGreaterThanOrEqual(1, $counts['renewal:miss'] ?? 0);
        self::assertSame(1, $counts['renewal:hit'] ?? null);
    }

    public function testSignsCallsWithTheProofSenderOfTheOptions(): void
    {
        $proof = new class implements ZitadelProofSenderInterface {
            public function prove(RequestInterface $request, ?ZitadelAccessToken $token, ?string $nonce = null): RequestInterface
            {
                return $request->withHeader('Proof', 'yes');
            }
        };
        $auth = $this->auth(new ZitadelAuthOptions(clock: $this->clock, proofSender: $proof));
        $inner = new ZitadelScriptedTransport(static fn(): Response => new Response());
        $session = $this->logIn($auth)->session;
        $this->issuer->answer('/token', ['access_token' => 'a', 'token_type' => 'Bearer']);
        foreach ([$auth->tokens->session($session), $auth->serviceTokens()] as $source) {
            new ZitadelAuthorizedClient($inner, $source, ['https://api.test'])->sendRequest(new Request('GET', 'https://api.test/x'));
        }

        self::assertSame(['yes', 'yes'], array_map(static fn(RequestInterface $r): string => $r->getHeaderLine('Proof'), $inner->requests));
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function shared(): iterable
    {
        return Vectors::cases('resources', 'audience');
    }

    /** @param array<string, mixed> $case */
    #[DataProvider('shared')]
    public function testJudgesTheAudienceAsTheSharedVectors(array $case): void
    {
        $project = isset($case['project']) ? Vectors::text($case['project']) : null;
        $resource = Vectors::text($case['resource']);
        $auth = $this->auth($case['dialect'] === 'v5' ? new ZitadelAuthOptions(clock: $this->clock, dialect: new ZitadelV5Dialect()) : null);
        $session = $this->logInFor($auth, [$resource], $project);
        $jwt = $this->issuer->sign(['aud' => $case['aud']], $this->clock->now()->getTimestamp());
        $this->issuer->answer('/token', ['access_token' => $jwt, 'token_type' => 'Bearer', 'expires_in' => 300]);
        $accepted = true;
        try {
            $auth->tokens->accessTokenFor($session, new ZitadelResourceUrl($resource));
        } catch (ZitadelTokenInvalidException) {
            $accepted = false;
        }

        self::assertSame($case['accepted'], $accepted);
    }
}
