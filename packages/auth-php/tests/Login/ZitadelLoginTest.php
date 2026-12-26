<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Login;

use PHPUnit\Framework\Attributes\DataProvider;
use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\Authorize\ZitadelAuthorizeAnswer;
use Zitadel\Auth\Authorize\ZitadelAuthorizeRequest;
use Zitadel\Auth\Authorize\ZitadelAuthorizeStepInterface;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Failure\ZitadelAssuranceRequiredException;
use Zitadel\Auth\Failure\ZitadelCallbackInvalidException;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelLoginRefusedException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Login\ZitadelLoginHookInterface;
use Zitadel\Auth\Login\ZitadelLoginStartOptions;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Tests\AuthTestCase;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

final class ZitadelLoginTest extends AuthTestCase
{
    public function testStartsWithPkceStateAndNonce(): void
    {
        $redirect = $this->auth()->login->start(new ZitadelLoginStartOptions(scopes: [new ZitadelScope('orders:read')]));
        parse_str((string) $redirect->location->getRawQuery(), $query);

        self::assertSame('/authorize', $redirect->location->getPath());
        self::assertSame('S256', $query['code_challenge_method'] ?? null);
        self::assertSame('https://app.example.com/auth/callback', $query['redirect_uri'] ?? null);
        self::assertIsString($query['scope'] ?? null);
        self::assertStringStartsWith('openid offline_access orders:read', $query['scope']);
        self::assertArrayHasKey('nonce', $query);
    }

    public function testConfiguredScopesReplaceTheDefault(): void
    {
        $config = $this->config();
        $auth = new ZitadelAuth(
            new ZitadelAuthConfig(
                $config->issuer,
                $config->clientId,
                $config->clientSecret,
                $config->redirectUrl,
                $config->secrets,
                $config->lifetime,
                [new ZitadelScope('profile')],
            ),
            $this->http(),
            $this->cache,
            new ZitadelAuthOptions(clock: $this->clock),
        );
        parse_str((string) $auth->login->start()->location->getRawQuery(), $query);

        self::assertIsString($query['scope'] ?? null);
        self::assertStringStartsWith('openid profile', $query['scope']);
        self::assertStringNotContainsString('offline_access', $query['scope']);
    }

    public function testSendsTheVerifierAndDropsProtocolClaims(): void
    {
        $result = $this->logIn($this->auth());

        $token = array_values(array_filter(
            $this->issuer->requests,
            static fn(\Psr\Http\Message\RequestInterface $r): bool => $r->getUri()->getPath() === '/token',
        ));
        parse_str((string) $token[0]->getBody(), $form);

        self::assertArrayHasKey('code_verifier', $form);
        self::assertNull($result->session->claims->get('nonce'));
        self::assertSame('sid-1', $result->session->serverSessionId?->value);
    }

    /** @param array<string, mixed> $claims */
    #[DataProvider('badIdTokens')]
    public function testRefusesABadIdToken(array $claims): void
    {
        $this->expectException(ZitadelTokenInvalidException::class);

        $this->logIn($this->auth(), $claims);
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function badIdTokens(): iterable
    {
        yield 'nonce' => [['nonce' => 'other']];
        yield 'audience' => [['aud' => 'other']];
        yield 'party' => [['azp' => 'other']];
        yield 'issuer' => [['iss' => 'https://evil.test']];
    }

    public function testAcceptsAnAttemptOnce(): void
    {
        $auth = $this->auth();
        $redirect = $auth->login->start();
        parse_str((string) $redirect->location->getRawQuery(), $query);
        self::assertIsString($query['state'] ?? null);
        $callback = $this->request($redirect->cookies, ['code' => 'c', 'state' => $query['state']]);
        $this->issuer->answer('/token', ['error' => 'invalid_grant'], 400);
        try {
            $auth->login->finish($callback);
        } catch (\Zitadel\Auth\Failure\ZitadelServerRefusedException) {
        }

        $this->expectException(ZitadelCallbackInvalidException::class);
        $auth->login->finish($callback);
    }

    public function testRefusesAnUnknownState(): void
    {
        $auth = $this->auth();
        $redirect = $auth->login->start();
        $this->expectException(ZitadelCallbackInvalidException::class);

        $auth->login->finish($this->request($redirect->cookies, ['code' => 'c', 'state' => 'forged']));
    }

    public function testReportsARefusalOfTheLoginPage(): void
    {
        $auth = $this->auth();
        $redirect = $auth->login->start();
        parse_str((string) $redirect->location->getRawQuery(), $query);
        self::assertIsString($query['state'] ?? null);
        $this->expectException(ZitadelLoginRefusedException::class);

        $auth->login->finish($this->request($redirect->cookies, ['error' => 'access_denied', 'state' => $query['state']]));
    }

    public function testIgnoresAForeignReturnAddress(): void
    {
        self::assertSame('/', $this->logIn($this->auth(), returnTo: '//evil.com')->returnTo->toString());
    }

    public function testRefusesAWeakLoginWhenStrengthWasAsked(): void
    {
        $auth = $this->auth();
        $redirect = $auth->login->start(new ZitadelLoginStartOptions(assurance: new ZitadelAssurance(mfa: true)));
        parse_str((string) $redirect->location->getRawQuery(), $query);
        self::assertIsString($query['state'] ?? null);
        self::assertSame('mfa', $query['acr_values'] ?? null);
        $now = $this->clock->now()->getTimestamp();
        $this->issuer->answer('/token', [
            'access_token' => 'a',
            'token_type' => 'Bearer',
            'id_token' => $this->issuer->sign(['aud' => self::CLIENT, 'sub' => 'u', 'nonce' => $query['nonce'] ?? null], $now),
        ]);
        $this->expectException(ZitadelAssuranceRequiredException::class);

        $auth->login->finish($this->request($redirect->cookies, ['code' => 'c', 'state' => $query['state']]));
    }

    public function testRefusesTheLoginWhenAHookThrows(): void
    {
        $hook = new class implements ZitadelLoginHookInterface {
            public function afterLogin(ZitadelUserSession $session): ZitadelUserSession
            {
                throw new \DomainException('blocked');
            }
        };
        $this->expectException(ZitadelLoginRefusedException::class);

        $this->logIn($this->auth(new ZitadelAuthOptions(clock: $this->clock, loginHooks: [$hook])));
    }

    public function testRefusesAnOwnStepThatChangesTheProtocol(): void
    {
        $step = new class implements ZitadelAuthorizeStepInterface {
            public function prepare(ZitadelAuthorizeRequest $request): ZitadelAuthorizeRequest
            {
                return $request->withParameter('redirect_uri', 'https://evil.test');
            }

            public function accept(ZitadelAuthorizeAnswer $answer): ZitadelAuthorizeAnswer
            {
                return $answer;
            }
        };
        $this->expectException(ZitadelConfigInvalidException::class);

        $this->auth(new ZitadelAuthOptions(clock: $this->clock, authorizeSteps: [$step]))->login->start();
    }

    public function testAsksForSeveralApisInTheLoginAndTheCodeExchange(): void
    {
        $auth = $this->auth();
        $options = new \Zitadel\Auth\Login\ZitadelLoginStartOptions(
            resources: [
                new \Zitadel\Auth\Identifier\ZitadelResourceUrl('https://a.test'),
                new \Zitadel\Auth\Identifier\ZitadelResourceUrl('https://b.test'),
            ],
            projects: ['https://b.test' => new \Zitadel\Auth\Identifier\ZitadelProjectId('287123')],
        );
        $query = (string) $auth->login->start($options)->location->getRawQuery();
        self::assertStringContainsString('resource=https%3A%2F%2Fa.test&resource=https%3A%2F%2Fb.test', $query);
        parse_str($query, $asked);
        self::assertIsString($asked['scope'] ?? null);
        self::assertStringContainsString('urn:zitadel:iam:org:project:id:287123:aud', $asked['scope']);

        $session = $this->logIn($auth, options: $options)->session;
        self::assertStringContainsString(
            'resource=https%3A%2F%2Fa.test&resource=https%3A%2F%2Fb.test',
            implode(' ', array_map(static fn(\Psr\Http\Message\RequestInterface $r): string => (string) $r->getBody(), $this->issuer->requests)),
        );
        $kept = $auth->sessions->load($this->request($auth->sessions->save($session)));
        self::assertSame(['https://a.test', 'https://b.test'], array_keys($kept->resources ?? []));
        self::assertSame('287123', ($kept->resourceProjects ?? [])['https://b.test']->value);
    }

    public function testRefusesAProjectOfAnApiThatIsNotAskedFor(): void
    {
        $this->expectException(\Zitadel\Auth\Failure\ZitadelConfigInvalidException::class);
        $this->auth()->login->start(new \Zitadel\Auth\Login\ZitadelLoginStartOptions(
            projects: ['https://b.test' => new \Zitadel\Auth\Identifier\ZitadelProjectId('287123')],
        ));
    }
}
