<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Login;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\Attributes\TestWith;
use Psr\Http\Message\RequestInterface;
use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\Authorize\ZitadelAuthorizeAnswer;
use Zitadel\Auth\Authorize\ZitadelAuthorizeRequest;
use Zitadel\Auth\Authorize\ZitadelAuthorizeStepInterface;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Dialect\ZitadelV4Dialect;
use Zitadel\Auth\Failure\ZitadelAssuranceRequiredException;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelCallbackInvalidException;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelIssuerMismatchException;
use Zitadel\Auth\Failure\ZitadelLoginRefusedException;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Failure\ZitadelTryAgainException;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelProjectId;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Login\ZitadelLoginHookInterface;
use Zitadel\Auth\Login\ZitadelLoginStartOptions;
use Zitadel\Auth\Login\ZitadelLoopbackLogin;
use Zitadel\Auth\Login\ZitadelPrompt;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Tests\AuthTestCase;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

final class LoginTest extends AuthTestCase
{
    /** @var list<resource> */
    private array $sockets = [];

    /** @param \Closure(self): void $case */
    #[DataProvider('loginCases')]
    public function testLogin(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function loginCases(): iterable
    {
        yield 'goes to the authorization endpoint' => [static function (self $t): void {
            $auth = $t->auth();
            $redirect = $auth->login->start(new ZitadelLoginStartOptions('/orders', scopes: [new ZitadelScope('orders:read')]));
            parse_str((string) $redirect->location->getRawQuery(), $query);

            self::assertSame('/authorize', $redirect->location->getPath());
            self::assertSame('code', $query['response_type'] ?? null);
        }];
        yield 'uses PKCE with SHA-256' => [static function (self $t): void {
            $auth = $t->auth();
            $redirect = $auth->login->start(new ZitadelLoginStartOptions('/orders', scopes: [new ZitadelScope('orders:read')]));
            parse_str((string) $redirect->location->getRawQuery(), $query);

            self::assertSame('S256', $query['code_challenge_method'] ?? null);
        }];
        yield 'starts with the team, the login hint and the prompt' => [static function (self $t): void {
            $redirect = $t->auth(new ZitadelAuthOptions(clock: $t->clock, dialect: new ZitadelV4Dialect()))->login->start(new ZitadelLoginStartOptions(
                loginHint: 'a@b.c',
                team: new ZitadelTeamId('t1'),
                prompt: ZitadelPrompt::Login,
            ));
            parse_str((string) $redirect->location->getRawQuery(), $query);

            self::assertIsString($query['scope'] ?? null);
            self::assertStringContainsString('urn:zitadel:iam:org:id:t1', $query['scope']);
            self::assertSame('a@b.c', $query['login_hint'] ?? null);
            self::assertSame('login', $query['prompt'] ?? null);
            self::assertStringStartsWith('__Host-zitadel-attempt=', $redirect->cookies[0]->toHeader());
            self::assertIsString($query['state'] ?? null);
            self::assertStringNotContainsString($query['state'], $redirect->cookies[0]->toHeader());
        }];
        yield 'keeps offline_access when it is configured' => [static function (self $t): void {
            parse_str((string) $t->configured([new ZitadelScope('offline_access')])->login->start()->location->getRawQuery(), $query);

            self::assertSame('openid offline_access', implode(' ', array_filter(explode(' ', is_string($query['scope'] ?? null) ? $query['scope'] : ''), static fn(string $one): bool => !str_starts_with($one, 'urn:'))));
        }];
        yield 'keeps offline_access when the configured list is empty' => [static function (self $t): void {
            parse_str((string) $t->configured([])->login->start()->location->getRawQuery(), $query);

            self::assertSame('openid offline_access', implode(' ', array_filter(explode(' ', is_string($query['scope'] ?? null) ? $query['scope'] : ''), static fn(string $one): bool => !str_starts_with($one, 'urn:'))));
        }];
        yield 'names the callback' => [static function (self $t): void {
            $auth = $t->auth();
            $redirect = $auth->login->start(new ZitadelLoginStartOptions('/orders', scopes: [new ZitadelScope('orders:read')]));
            parse_str((string) $redirect->location->getRawQuery(), $query);

            self::assertSame('https://app.example.com/auth/callback', $query['redirect_uri'] ?? null);
        }];
        yield 'asks for the default and the given scopes' => [static function (self $t): void {
            $auth = $t->auth();
            $redirect = $auth->login->start(new ZitadelLoginStartOptions('/orders', scopes: [new ZitadelScope('orders:read')]));
            parse_str((string) $redirect->location->getRawQuery(), $query);

            self::assertIsString($query['scope'] ?? null);
            self::assertStringStartsWith('openid offline_access orders:read', $query['scope']);
        }];
        yield 'sends a nonce' => [static function (self $t): void {
            $auth = $t->auth();
            $redirect = $auth->login->start(new ZitadelLoginStartOptions('/orders', scopes: [new ZitadelScope('orders:read')]));
            parse_str((string) $redirect->location->getRawQuery(), $query);

            self::assertArrayHasKey('nonce', $query);
        }];
        yield 'gives the user and the team' => [static function (self $t): void {
            $result = $t->logInToOrders();
            $session = $result->session;

            self::assertSame('user-1', $session->userId->value);
            self::assertSame('acme', $session->principal(new ZitadelV4Dialect())->team?->value);
        }];
        yield 'keeps the session of the server' => [static function (self $t): void {
            $result = $t->logInToOrders();
            $session = $result->session;

            self::assertSame('sid-1', $session->serverSessionId?->value);
        }];
        yield 'returns to the asked page' => [static function (self $t): void {
            $result = $t->logInToOrders();
            $session = $result->session;

            self::assertSame('/orders', $result->returnTo->toString());
        }];
        yield 'sets cookies' => [static function (self $t): void {
            $result = $t->logInToOrders();
            $session = $result->session;

            self::assertNotSame([], $result->cookies);
        }];
        yield 'keeps no nonce in the session' => [static function (self $t): void {
            $result = $t->logInToOrders();
            $session = $result->session;

            self::assertNull($session->claims->get('nonce'));
        }];
        yield 'keeps the refresh token' => [static function (self $t): void {
            $result = $t->logInToOrders();
            $session = $result->session;

            self::assertNotNull($session->tokens->refreshToken);
        }];
        yield 'grants the asked scopes when the answer names none' => [static function (self $t): void {
            $result = $t->logInToOrders();
            $session = $result->session;

            self::assertContains('orders:read', array_column($session->tokens->scopes, 'value'));
        }];
        yield 'sends the code verifier' => [static function (self $t): void {
            $t->logInToOrders();
            $exchange = array_values(array_filter(
                $t->issuer->requests,
                static fn(RequestInterface $r): bool => $r->getUri()->getPath() === '/token',
            ));
            parse_str((string) array_last($exchange)?->getBody(), $form);

            self::assertArrayHasKey('code_verifier', $form);
        }];
        yield 'configured scopes replace the default ones' => [static function (self $t): void {
            parse_str((string) $t->configured()->login->start()->location->getRawQuery(), $query);

            self::assertIsString($query['scope'] ?? null);
            self::assertStringStartsWith('openid profile', $query['scope']);
            self::assertStringNotContainsString('offline_access', $query['scope']);
        }];
        yield 'the options are empty by default' => [static function (self $t): void {
            $defaults = new ZitadelLoginStartOptions();

            self::assertNull($defaults->returnTo);
            self::assertSame([], $defaults->scopes);
        }];
        yield 'the prompts' => [static function (self $t): void {
            self::assertSame(['none', 'login', 'consent', 'select_account', 'create'], array_column(ZitadelPrompt::cases(), 'value'));
        }];
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('finishRefusalsCases')]
    public function testFinishRefusals(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function finishRefusalsCases(): iterable
    {
        yield 'other state' => [static function (self $t): void {
            [$auth, $redirect, $state] = $t->attemptLogin();
            try {
                $auth->login->finish($t->request($redirect->cookies, ['code' => 'c', 'state' => 'x']));
                self::fail('The callback was accepted.');
            } catch (ZitadelAuthException $e) {
                self::assertInstanceOf(ZitadelCallbackInvalidException::class, $e);
            }
            // The refusal leaves the attempt valid.
            $t->answerWithUser($redirect);
            self::assertSame('u', $auth->login->finish($t->request($redirect->cookies, ['code' => 'c', 'state' => $state]))->session->userId->value);
        }];
        yield 'other issuer' => [static function (self $t): void {
            [$auth, $redirect, $state] = $t->attemptLogin();
            try {
                $auth->login->finish($t->request($redirect->cookies, ['code' => 'c', 'state' => $state, 'iss' => 'https://evil']));
                self::fail('The callback was accepted.');
            } catch (ZitadelAuthException $e) {
                self::assertInstanceOf(ZitadelIssuerMismatchException::class, $e);
            }
            // The refusal leaves the attempt valid.
            $t->answerWithUser($redirect);
            self::assertSame('u', $auth->login->finish($t->request($redirect->cookies, ['code' => 'c', 'state' => $state]))->session->userId->value);
        }];
        yield 'refused' => [static function (self $t): void {
            [$auth, $redirect, $state] = $t->attemptLogin();
            try {
                $auth->login->finish($t->request($redirect->cookies, ['error' => 'access_denied', 'state' => $state]));
                self::fail('The callback was accepted.');
            } catch (ZitadelAuthException $e) {
                self::assertInstanceOf(ZitadelLoginRefusedException::class, $e);
            }
            // The refusal leaves the attempt valid.
            $t->answerWithUser($redirect);
            self::assertSame('u', $auth->login->finish($t->request($redirect->cookies, ['code' => 'c', 'state' => $state]))->session->userId->value);
        }];
        yield 'no cookie' => [static function (self $t): void {
            [$auth, $redirect, $state] = $t->attemptLogin();
            try {
                $auth->login->finish($t->request([], ['code' => 'c', 'state' => $state]));
                self::fail('The callback was accepted.');
            } catch (ZitadelAuthException $e) {
                self::assertInstanceOf(ZitadelCallbackInvalidException::class, $e);
            }
            // The refusal leaves the attempt valid.
            $t->answerWithUser($redirect);
            self::assertSame('u', $auth->login->finish($t->request($redirect->cookies, ['code' => 'c', 'state' => $state]))->session->userId->value);
        }];
        yield 'an attempt works once' => [static function (self $t): void {
            [$auth, $redirect, $state] = $t->attemptLogin();
            $t->answerWithUser($redirect);
            $callback = $t->request($redirect->cookies, ['code' => 'c', 'state' => $state]);
            $auth->login->finish($callback);
            $t->expectException(ZitadelCallbackInvalidException::class);
            $auth->login->finish($callback);
        }];
        yield 'an attempt is used also when the code exchange fails' => [static function (self $t): void {
            [$auth, $redirect, $state] = $t->attemptLogin();
            $callback = $t->request($redirect->cookies, ['code' => 'c', 'state' => $state]);
            $t->issuer->answer('/token', ['error' => 'invalid_grant'], 400);
            foreach ([ZitadelServerRefusedException::class, ZitadelCallbackInvalidException::class] as $expected) {
                try {
                    $auth->login->finish($callback);
                    self::fail('The callback was accepted.');
                } catch (ZitadelAuthException $e) {
                    self::assertInstanceOf($expected, $e);
                }
            }
        }];
        yield 'a failed code exchange leaves only a short replay entry' => [static function (self $t): void {
            [$auth, $redirect, $state] = $t->attemptLogin();
            $callback = $t->request($redirect->cookies, ['code' => 'c', 'state' => $state]);
            $t->issuer->answer('/token', ['error' => 'invalid_grant'], 400);
            try {
                $auth->login->finish($callback);
                self::fail('The callback was accepted.');
            } catch (ZitadelAuthException) {
            }
            $key = 'zitadel:attempt:' . rtrim(strtr(base64_encode(hash('sha256', $state, true)), '+/', '-_'), '=');
            self::assertNotNull($t->cache->get($key));
            $t->clock->advance(1);
            self::assertNull($t->cache->get($key));
        }];
        yield 'a state without a code' => [static function (self $t): void {
            [$auth, $redirect, $state] = $t->attemptLogin();
            try {
                $auth->login->finish($t->request($redirect->cookies, ['state' => $state]));
                self::fail('The callback was accepted.');
            } catch (ZitadelAuthException $e) {
                self::assertInstanceOf(ZitadelCallbackInvalidException::class, $e);
            }

            self::assertSame([], array_values(array_filter(
                $t->issuer->requests,
                static fn(RequestInterface $r): bool => $r->getUri()->getPath() === '/token',
            )));
        }];
        yield 'an expired attempt' => [static function (self $t): void {
            [$auth, $redirect, $state] = $t->attemptLogin();
            $t->answerWithUser($redirect);
            $callback = $t->request($redirect->cookies, ['code' => 'c', 'state' => $state]);
            $t->clock->advance(601);
            $t->expectException(ZitadelCallbackInvalidException::class);

            $auth->login->finish($callback);
        }];
        yield 'an ID token with another nonce' => [static function (self $t): void {
            $t->expectException(ZitadelTokenInvalidException::class);
            $t->logIn($t->auth(), ['nonce' => 'other']);
        }];
        yield 'an ID token with another audience' => [static function (self $t): void {
            $t->expectException(ZitadelTokenInvalidException::class);
            $t->logIn($t->auth(), ['aud' => 'other']);
        }];
        yield 'an ID token with another party' => [static function (self $t): void {
            $t->expectException(ZitadelTokenInvalidException::class);
            $t->logIn($t->auth(), ['azp' => 'other']);
        }];
        yield 'an ID token with another issuer' => [static function (self $t): void {
            $t->expectException(ZitadelTokenInvalidException::class);
            $t->logIn($t->auth(), ['iss' => 'https://evil.test']);
        }];
        yield 'a return address of another site is dropped' => [static function (self $t): void {
            self::assertSame('/', $t->logIn($t->auth(), returnTo: '//evil.com')->returnTo->toString());
        }];
    }

    public function testTheRefusalKeepsTheCauseOfAHook(): void
    {
        $cause = new \DomainException('blocked');
        $hook = new readonly class ($cause) implements ZitadelLoginHookInterface {
            public function __construct(private \Throwable $cause) {}

            #[\Override]
            public function afterLogin(ZitadelUserSession $session): ZitadelUserSession
            {
                throw $this->cause;
            }
        };
        try {
            $this->logIn($this->auth(new ZitadelAuthOptions(clock: $this->clock, loginHooks: [$hook])));
            self::fail('The hook did not refuse.');
        } catch (ZitadelLoginRefusedException $e) {
            self::assertSame($cause, $e->getPrevious());
        }
    }

    public function testAHookMayNotChangeTheUser(): void
    {
        $changing = new readonly class ($this->clock) implements ZitadelLoginHookInterface {
            public function __construct(private \Psr\Clock\ClockInterface $clock) {}

            #[\Override]
            public function afterLogin(ZitadelUserSession $session): ZitadelUserSession
            {
                return new ZitadelUserSession(
                    id: $session->id,
                    userId: new ZitadelUserId('other-user'),
                    tokens: $session->tokens,
                    createdAt: $session->createdAt,
                    lastUsed: $session->lastUsed,
                    clock: $this->clock,
                );
            }
        };
        $this->expectException(ZitadelConfigInvalidException::class);
        $this->logIn($this->auth(new ZitadelAuthOptions(clock: $this->clock, loginHooks: [$changing])));
    }

    public function testHookRefuses(): void
    {
        $hook = new class implements ZitadelLoginHookInterface {
            #[\Override]
            public function afterLogin(ZitadelUserSession $session): ZitadelUserSession
            {
                throw new \DomainException('blocked');
            }
        };
        try {
            $this->logIn($this->auth(new ZitadelAuthOptions(clock: $this->clock, loginHooks: [$hook])));
            self::fail('The hook did not refuse.');
        } catch (ZitadelLoginRefusedException) {
        }
        // A login for a team must give a session of that team.
        try {
            $this->logIn($this->auth(), options: new ZitadelLoginStartOptions(team: new \Zitadel\Auth\Identifier\ZitadelTeamId('other')));
            self::fail('The session has another team.');
        } catch (ZitadelLoginRefusedException) {
        }
        $changing = new class implements ZitadelLoginHookInterface {
            #[\Override]
            public function afterLogin(ZitadelUserSession $session): ZitadelUserSession
            {
                return $session->withTokens(clone $session->tokens);
            }
        };
        $this->expectException(ZitadelConfigInvalidException::class);
        $this->logIn($this->auth(new ZitadelAuthOptions(clock: $this->clock, loginHooks: [$changing])));
    }

    #[TestWith([['other']], 'a list')]
    #[TestWith([1], 'a number')]
    public function testAnAuthorizedPartyThatIsNotAStringIsRefused(mixed $party): void
    {
        [$auth, $redirect, $state] = $this->attemptLogin();
        parse_str((string) $redirect->location->getRawQuery(), $query);
        $this->issuer->answer('/token', [
            'access_token' => 'a',
            'token_type' => 'Bearer',
            'id_token' => $this->issuer->sign(
                ['aud' => self::CLIENT, 'sub' => 'u', 'nonce' => $query['nonce'] ?? null, 'azp' => $party],
                $this->clock->now()->getTimestamp(),
                'JWT',
            ),
        ]);
        $this->expectException(ZitadelTokenInvalidException::class);

        $auth->login->finish($this->request($redirect->cookies, ['code' => 'c', 'state' => $state]));
    }

    public function testAssuranceRefused(): void
    {
        $auth = $this->auth();
        $options = new ZitadelLoginStartOptions(assurance: new ZitadelAssurance(mfa: true));
        parse_str((string) $auth->login->start($options)->location->getRawQuery(), $query);
        self::assertSame('mfa', $query['acr_values'] ?? null);
        $this->expectException(ZitadelAssuranceRequiredException::class);

        $this->logIn($auth, options: $options);
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('ownStepCannotReplaceSecurityValuesCases')]
    public function testOwnStepCannotReplaceSecurityValues(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function ownStepCannotReplaceSecurityValuesCases(): iterable
    {
        yield 'state' => [static function (self $t): void {
            $t->refusesAStepThatReplaces('state');
        }];
        yield 'redirect_uri' => [static function (self $t): void {
            $t->refusesAStepThatReplaces('redirect_uri');
        }];
        yield 'scope' => [static function (self $t): void {
            $t->refusesAStepThatReplaces('scope');
        }];
        yield 'request' => [static function (self $t): void {
            $t->refusesAStepThatReplaces('request');
        }];
        yield 'appends scope' => [static function (self $t): void {
            $t->refusesAStepThatReplaces('scope', true);
        }];
        yield 'appends state' => [static function (self $t): void {
            $t->refusesAStepThatReplaces('state', true);
        }];
    }

    private function refusesAStepThatReplaces(string $name, bool $append = false): void
    {
        $step = new readonly class ($name, $append) implements ZitadelAuthorizeStepInterface {
            public function __construct(private string $name, private bool $append) {}

            #[\Override]
            public function prepare(ZitadelAuthorizeRequest $request): ZitadelAuthorizeRequest
            {
                if (!$this->append) {
                    return $request->withParameter($this->name, 'mine');
                }
                $current = $request->parameters[$this->name] ?? '';

                return $request->withParameter($this->name, [is_string($current) ? $current : '', 'mine']);
            }

            #[\Override]
            public function accept(ZitadelAuthorizeAnswer $answer): ZitadelAuthorizeAnswer
            {
                return $answer;
            }
        };
        try {
            $this->auth(new ZitadelAuthOptions(clock: $this->clock, authorizeSteps: [$step]))->login->start();
            self::fail('The step replaced ' . $name);
        } catch (ZitadelConfigInvalidException $e) {
            self::assertSame('config_invalid', $e->errorCode->value);
        }
    }

    public function testSecondTabStaysValid(): void
    {
        $auth = $this->auth();
        $first = $auth->login->start();
        $second = $auth->login->start(request: $this->request($first->cookies));
        parse_str((string) $first->location->getRawQuery(), $query);
        self::assertIsString($query['state'] ?? null);
        $this->issuer->answer('/token', [
            'access_token' => 'a',
            'token_type' => 'Bearer',
            'id_token' => $this->issuer->sign(
                ['aud' => self::CLIENT, 'sub' => 'u', 'nonce' => $query['nonce'] ?? null],
                $this->clock->now()->getTimestamp(),
                'JWT',
            ),
        ]);
        $result = $auth->login->finish($this->request($second->cookies, ['code' => 'c', 'state' => $query['state']]));

        self::assertSame('u', $result->session->userId->value);
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('loopbackCases')]
    public function testLoopback(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function loopbackCases(): iterable
    {
        yield 'logs in' => [static function (self $t): void {
            $set = $t->loopback()->login($t->opensTheBrowser(...), new ZitadelLoginStartOptions(), new \DateInterval('PT5S'));

            self::assertSame('a', $set->accessToken->reveal());
            self::assertArrayNotHasKey('client_secret', $t->issuer->lastForm());
        }];
        yield 'refuses another state' => [static function (self $t): void {
            $wrong = function (\Uri\Rfc3986\Uri $address) use ($t): void {
                parse_str((string) $address->getRawQuery(), $query);
                self::assertIsString($query['redirect_uri'] ?? null);
                $t->answer($query['redirect_uri'], 'code=c&state=wrong');
            };
            // The listener waits for the answer of this login, so it gives up.
            $t->expectException(ZitadelTryAgainException::class);
            $t->loopback()->login($wrong, new ZitadelLoginStartOptions(), new \DateInterval('PT1S'));
        }];
        yield 'an address that cannot be opened' => [static function (self $t): void {
            $t->expectException(ZitadelLoginRefusedException::class);
            $t->loopback()->login(static fn() => throw new \RuntimeException('no browser'), new ZitadelLoginStartOptions());
        }];
        yield 'gives up after the time limit' => [static function (self $t): void {
            $t->expectException(ZitadelTryAgainException::class);
            $t->loopback()->login(static function (): void {}, new ZitadelLoginStartOptions(), new \DateInterval('PT0S'));
        }];
    }

    public function testAnotherStateIsAnsweredNotFoundWhileTheLoginWaits(): void
    {
        $wrong = function (\Uri\Rfc3986\Uri $address): void {
            parse_str((string) $address->getRawQuery(), $query);
            self::assertIsString($query['redirect_uri'] ?? null);
            $this->answer($query['redirect_uri'], 'code=c&state=wrong');
        };
        try {
            $this->loopback()->login($wrong, new ZitadelLoginStartOptions(), new \DateInterval('PT1S'));
            self::fail('The login did not wait for its answer.');
        } catch (ZitadelTryAgainException) {
        }
        $socket = array_last($this->sockets);
        self::assertIsResource($socket);
        stream_set_timeout($socket, 1);

        self::assertSame("HTTP/1.1 404 Not Found\r\n", fgets($socket));
    }

    /** Answers the login as a browser does. */
    private function opensTheBrowser(\Uri\Rfc3986\Uri $address): void
    {
        parse_str((string) $address->getRawQuery(), $query);
        self::assertIsString($query['redirect_uri'] ?? null);
        self::assertIsString($query['state'] ?? null);
        self::assertIsString($query['nonce'] ?? null);
        $now = $this->clock->now()->getTimestamp();
        $this->issuer->answer('/token', [
            'access_token' => 'a',
            'token_type' => 'Bearer',
            'id_token' => $this->issuer->sign(['aud' => self::CLIENT, 'sub' => 'u', 'nonce' => $query['nonce']], $now, 'JWT'),
        ]);
        $this->answer($query['redirect_uri'], 'code=c&state=' . $query['state']);
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('theSessionKeepsTheResourcesOfTheLoginCases')]
    public function testTheSessionKeepsTheResourcesOfTheLogin(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function theSessionKeepsTheResourcesOfTheLoginCases(): iterable
    {
        yield 'the login asks for them' => [static function (self $t): void {
            $query = (string) $t->auth(new ZitadelAuthOptions(clock: $t->clock, dialect: new ZitadelV4Dialect()))->login->start(new ZitadelLoginStartOptions(
                resources: [new ZitadelResourceUrl('https://a.test'), new ZitadelResourceUrl('https://b.test')],
                projects: ['https://b.test' => new ZitadelProjectId('287123')],
            ))->location->getRawQuery();

            self::assertStringContainsString('resource=https%3A%2F%2Fa.test&resource=https%3A%2F%2Fb.test', $query);
            parse_str($query, $asked);
            self::assertIsString($asked['scope'] ?? null);
            self::assertStringContainsString('urn:zitadel:iam:org:project:id:287123:aud', $asked['scope']);
        }];
        yield 'the code exchange sends them' => [static function (self $t): void {
            $t->logIn($t->auth(), options: new ZitadelLoginStartOptions(
                resources: [new ZitadelResourceUrl('https://a.test'), new ZitadelResourceUrl('https://b.test')],
                projects: ['https://b.test' => new ZitadelProjectId('287123')],
            ));

            self::assertStringContainsString(
                'resource=https%3A%2F%2Fa.test&resource=https%3A%2F%2Fb.test',
                implode(' ', array_map(static fn(RequestInterface $r): string => (string) $r->getBody(), $t->issuer->requests)),
            );
        }];
        yield 'the session keeps them' => [static function (self $t): void {
            $auth = $t->auth();
            $session = $t->logIn($auth, options: new ZitadelLoginStartOptions(
                resources: [new ZitadelResourceUrl('https://a.test'), new ZitadelResourceUrl('https://b.test')],
                projects: ['https://b.test' => new ZitadelProjectId('287123')],
            ))->session;
            $kept = $auth->sessions->load($t->request($auth->sessions->save($session)));

            self::assertSame(['https://a.test', 'https://b.test'], array_keys($kept->resources ?? []));
            self::assertNull($kept->resources['https://a.test'] ?? null);
            self::assertSame('287123', ($kept->resourceProjects ?? [])['https://b.test']->value);
        }];
        yield 'a project without its resource is refused' => [static function (self $t): void {
            $t->expectException(ZitadelConfigInvalidException::class);
            $t->auth()->login->start(new ZitadelLoginStartOptions(projects: ['https://b.test' => new ZitadelProjectId('287123')]));
        }];
    }

    private function logInToOrders(): \Zitadel\Auth\Login\ZitadelLoginResult
    {
        return $this->logIn(
            $this->auth(),
            ['urn:zitadel:iam:user:resourceowner:id' => 'acme'],
            options: new ZitadelLoginStartOptions('/orders', scopes: [new ZitadelScope('orders:read')]),
        );
    }

    /** @return array{ZitadelAuth, \Zitadel\Auth\Login\ZitadelRedirect, string} a started login and its state */
    private function attemptLogin(): array
    {
        $auth = $this->auth();
        $redirect = $auth->login->start();
        parse_str((string) $redirect->location->getRawQuery(), $query);
        self::assertIsString($query['state'] ?? null);

        return [$auth, $redirect, $query['state']];
    }

    private function answerWithUser(\Zitadel\Auth\Login\ZitadelRedirect $redirect): void
    {
        parse_str((string) $redirect->location->getRawQuery(), $query);
        $this->issuer->answer('/token', [
            'access_token' => 'a',
            'token_type' => 'Bearer',
            'id_token' => $this->issuer->sign(
                ['aud' => self::CLIENT, 'sub' => 'u', 'nonce' => $query['nonce'] ?? null],
                $this->clock->now()->getTimestamp(),
                'JWT',
            ),
        ]);
    }

    #[\Override]
    protected function tearDown(): void
    {
        foreach ($this->sockets as $socket) {
            fclose($socket);
        }
    }

    /** @param list<ZitadelScope> $scopes */
    private function configured(array $scopes = [new ZitadelScope('profile')]): ZitadelAuth
    {
        $config = $this->config();

        return new ZitadelAuth(
            new ZitadelAuthConfig(
                $config->issuer,
                $config->clientId,
                $config->clientSecret,
                $config->redirectUrl,
                $config->secrets,
                $config->lifetime,
                $scopes,
            ),
            $this->http(),
            $this->cache,
            new ZitadelAuthOptions(clock: $this->clock),
        );
    }

    private function loopback(): ZitadelLoopbackLogin
    {
        $config = new ZitadelAuthConfig($this->issuer->issuer, new ZitadelClientId(self::CLIENT));
        $auth = new ZitadelAuth($config, $this->http(), $this->cache, new ZitadelAuthOptions(clock: $this->clock));

        return new ZitadelLoopbackLogin($auth->login);
    }

    private function answer(string $redirectUrl, string $query): void
    {
        $port = parse_url($redirectUrl, PHP_URL_PORT);
        $socket = stream_socket_client('tcp://127.0.0.1:' . (int) $port);
        self::assertNotFalse($socket);
        fwrite($socket, 'GET /callback?' . $query . " HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n");
        $this->sockets[] = $socket;
    }
}
