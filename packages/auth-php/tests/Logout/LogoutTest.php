<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Logout;

use Nyholm\Psr7\Response;
use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\Attributes\TestWith;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Log\NullLogger;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Failure\ZitadelCallbackInvalidException;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Grant\ZitadelTokenSet;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelServerSessionId;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Internal\Base64Url;
use Zitadel\Auth\Jose\ZitadelJwt;
use Zitadel\Auth\Jose\ZitadelKeySet;
use Zitadel\Auth\Jose\ZitadelPublicKey;
use Zitadel\Auth\Jose\ZitadelStandardAlgorithms;
use Zitadel\Auth\Logout\ZitadelBackChannelReceiver;
use Zitadel\Auth\Logout\ZitadelLogoutStartOptions;
use Zitadel\Auth\Logout\ZitadelLogoutTarget;
use Zitadel\Auth\Metadata\ZitadelDiscovery;
use Zitadel\Auth\Port\ZitadelFileLocker;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Port\ZitadelServices;
use Zitadel\Auth\Session\ZitadelCookie;
use Zitadel\Auth\Session\ZitadelMemoryStore;
use Zitadel\Auth\Session\ZitadelSessionIndexInterface;
use Zitadel\Auth\Session\ZitadelStoredSession;
use Zitadel\Auth\Session\ZitadelUserSessionRecord;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Testkit\ZitadelScriptedTransport;
use Zitadel\Auth\Tests\AuthTestCase;
use Zitadel\Auth\Tests\HostedFixture;
use Zitadel\Auth\Tests\TestKeys;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

final class LogoutTest extends AuthTestCase
{
    use HostedFixture;
    /** @return array{clientId: string, issuer: string, now: int, jwks: array{keys: list<array<string, string>>}, cases: list<array{name: string, token: string, accepted: bool}>} */
    private static function logoutVectors(): array
    {
        return [
            'cases' => [
                [
                    'name' => 'by session',
                    'token' => TestKeys::jws('rsa-1', '{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}', '{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"a","sid":"s1"}'),
                    'accepted' => true,
                ],
                [
                    'name' => 'by user, type JWT',
                    'token' => TestKeys::jws('rsa-1', '{"alg":"RS256","kid":"rsa-1","typ":"JWT"}', '{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"b","sub":"ada"}'),
                    'accepted' => true,
                ],
                [
                    'name' => 'no event',
                    'token' => TestKeys::jws('rsa-1', '{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}', '{"aud":"app","exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"c","sid":"s1"}'),
                    'accepted' => false,
                ],
                [
                    'name' => 'with nonce',
                    'token' => TestKeys::jws('rsa-1', '{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}', '{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"d","nonce":"n","sid":"s1"}'),
                    'accepted' => false,
                ],
                [
                    'name' => 'wrong audience',
                    'token' => TestKeys::jws('rsa-1', '{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}', '{"aud":"other","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"e","sid":"s1"}'),
                    'accepted' => false,
                ],
                [
                    'name' => 'wrong issuer',
                    'token' => TestKeys::jws('rsa-1', '{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}', '{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://evil.example.com","jti":"f","sid":"s1"}'),
                    'accepted' => false,
                ],
                [
                    'name' => 'expired',
                    'token' => TestKeys::jws('rsa-1', '{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}', '{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1799996400,"iat":1799996300,"iss":"https://zitadel.example.com","jti":"g","sid":"s1"}'),
                    'accepted' => false,
                ],
                [
                    'name' => 'no token ID',
                    'token' => TestKeys::jws('rsa-1', '{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}', '{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","sid":"s1"}'),
                    'accepted' => false,
                ],
                [
                    'name' => 'no user and no session',
                    'token' => TestKeys::jws('rsa-1', '{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}', '{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"h"}'),
                    'accepted' => false,
                ],
                [
                    'name' => 'empty type',
                    'token' => TestKeys::jws('rsa-1', '{"alg":"RS256","kid":"rsa-1","typ":""}', '{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"m","sid":"s1"}'),
                    'accepted' => false,
                ],
                [
                    'name' => 'empty token ID',
                    'token' => TestKeys::jws('rsa-1', '{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}', '{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"","sid":"s1"}'),
                    'accepted' => false,
                ],
                [
                    'name' => 'access token type',
                    'token' => TestKeys::jws('rsa-1', '{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}', '{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"i","sid":"s1"}'),
                    'accepted' => false,
                ],
                [
                    'name' => 'wrong key',
                    'token' => TestKeys::jws('other-rsa', '{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}', '{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"k","sid":"s1"}'),
                    'accepted' => false,
                ],
            ],
            'clientId' => 'app',
            'issuer' => 'https://zitadel.example.com',
            'jwks' => [
                'keys' => [
                    [
                        'use' => 'sig',
                        'kid' => 'rsa-1',
                        'alg' => 'RS256',
                        ...TestKeys::jwk('rsa-1'),
                    ],
                ],
            ],
            'now' => 1800000000,
        ];
    }

    private const string EVENT = 'http://schemas.openid.net/event/backchannel-logout';

    private ZitadelMemoryStore $store;

    /** @param \Closure(self): void $case */
    #[DataProvider('startAndFinishCases')]
    public function testStartsAndFinishesALogin(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function startAndFinishCases(): iterable
    {
        yield 'goes to the end session endpoint' => [static function (self $t): void {
            $auth = $t->stored();
            $login = $t->logIn($auth);
            $redirect = $auth->logout->start($t->request($login->cookies), new ZitadelLogoutStartOptions('/goodbye', revokeTokens: true));
            parse_str((string) $redirect->location->getRawQuery(), $query);

            self::assertSame('/logout', $redirect->location->getPath());
            self::assertIsString($query['state'] ?? null);
        }];
        yield 'sends the ID token' => [static function (self $t): void {
            $auth = $t->stored();
            $login = $t->logIn($auth);
            $redirect = $auth->logout->start($t->request($login->cookies), new ZitadelLogoutStartOptions('/goodbye', revokeTokens: true));
            parse_str((string) $redirect->location->getRawQuery(), $query);

            self::assertSame($login->session->tokens->idToken?->reveal(), $query['id_token_hint'] ?? null);
        }];
        yield 'names the callback' => [static function (self $t): void {
            $auth = $t->stored();
            $login = $t->logIn($auth);
            $redirect = $auth->logout->start($t->request($login->cookies), new ZitadelLogoutStartOptions('/goodbye', revokeTokens: true));
            parse_str((string) $redirect->location->getRawQuery(), $query);

            self::assertSame('https://app.example.com/auth/logout/callback', $query['post_logout_redirect_uri'] ?? null);
        }];
        yield 'ends the session' => [static function (self $t): void {
            $auth = $t->stored();
            $login = $t->logIn($auth);
            $redirect = $auth->logout->start($t->request($login->cookies), new ZitadelLogoutStartOptions('/goodbye', revokeTokens: true));
            parse_str((string) $redirect->location->getRawQuery(), $query);

            self::assertNull($t->store->read($login->session->id));
        }];
        yield 'revokes the tokens' => [static function (self $t): void {
            $auth = $t->stored();
            $login = $t->logIn($auth);
            $redirect = $auth->logout->start($t->request($login->cookies), new ZitadelLogoutStartOptions('/goodbye', revokeTokens: true));
            parse_str((string) $redirect->location->getRawQuery(), $query);

            self::assertSame(['refresh-1', 'access-1'], $t->revoked());
        }];
        yield 'removes the cookie' => [static function (self $t): void {
            $auth = $t->stored();
            $login = $t->logIn($auth);
            $redirect = $auth->logout->start($t->request($login->cookies), new ZitadelLogoutStartOptions('/goodbye', revokeTokens: true));
            parse_str((string) $redirect->location->getRawQuery(), $query);

            self::assertSame(0, $redirect->cookies[0]->maxAge);
        }];
        yield 'returns to the asked page' => [static function (self $t): void {
            $auth = $t->stored();
            $login = $t->logIn($auth);
            $redirect = $auth->logout->start($t->request($login->cookies), new ZitadelLogoutStartOptions('/goodbye', revokeTokens: true));
            parse_str((string) $redirect->location->getRawQuery(), $query);

            self::assertIsString($query['state'] ?? null);
            $back = $auth->logout->finish($t->request($redirect->cookies, ['state' => $query['state']]));

            self::assertSame('/goodbye', $back->location->toString());
        }];
        yield 'keeps a dot in the return address' => [static function (self $t): void {
            $auth = $t->stored();
            $login = $t->logIn($auth);
            $redirect = $auth->logout->start($t->request($login->cookies), new ZitadelLogoutStartOptions('/bye.html', revokeTokens: true));
            parse_str((string) $redirect->location->getRawQuery(), $query);

            self::assertIsString($query['state'] ?? null);
            $back = $auth->logout->finish($t->request($redirect->cookies, ['state' => $query['state']]));

            self::assertSame('/bye.html', $back->location->toString());
        }];
        yield 'refuses a shorter state' => [static function (self $t): void {
            $t->refusesAChangedState(static fn(string $state): string => substr($state, 1));
        }];
        yield 'refuses a longer state' => [static function (self $t): void {
            $t->refusesAChangedState(static fn(string $state): string => $state . 'x');
        }];
        yield 'refuses a state in another case' => [static function (self $t): void {
            $t->refusesAChangedState(static fn(string $state): string => strtoupper($state));
        }];
        yield 'is refused when the application did not seal the cookie' => [static function (self $t): void {
            $t->expectException(ZitadelCallbackInvalidException::class);

            $t->auth()->logout->finish($t->request([new ZitadelCookie('__Host-zitadel-logout', 'x./bye', null)], ['state' => 'x']));
        }];
        yield 'refuses another state' => [static function (self $t): void {
            $auth = $t->stored();
            $login = $t->logIn($auth);
            $redirect = $auth->logout->start($t->request($login->cookies), new ZitadelLogoutStartOptions('/goodbye', revokeTokens: true));
            parse_str((string) $redirect->location->getRawQuery(), $query);

            $t->expectException(ZitadelCallbackInvalidException::class);
            $auth->logout->finish($t->request($redirect->cookies, ['state' => 'x']));
        }];
    }

    public function testRevocationSkipsAResourceWithoutAToken(): void
    {
        $auth = $this->stored();
        $login = $this->logIn($auth);
        $asked = $login->session
            ->withResource(new ZitadelResourceUrl('https://payroll.example.com'), null)
            ->withResourceTokens(new ZitadelResourceUrl('https://orders.example.com'), new ZitadelTokenSet(new ZitadelAccessToken('orders-token')));
        self::assertNotSame([], $auth->sessions->save($asked));
        self::assertCount(2, $auth->sessions->load($this->request($login->cookies))->resources ?? []);

        $auth->logout->start($this->request($login->cookies), new ZitadelLogoutStartOptions(revokeTokens: true));

        self::assertSame(['refresh-1', 'access-1', 'orders-token'], $this->revoked());
    }

    public function testTheSessionEndsWhenATokenCannotBeCancelled(): void
    {
        $auth = $this->stored();
        $login = $this->logIn($auth);
        $this->issuer->answer('/revoke', [], 500);

        $auth->logout->start($this->request($login->cookies), new ZitadelLogoutStartOptions(revokeTokens: true));

        self::assertNull($this->store->read($login->session->id));
    }

    public function testTheCookieIsClearedWhenTheMetadataCannotBeRead(): void
    {
        $login = $this->logIn($this->stored());
        $this->issuer->answer('/.well-known/openid-configuration', [], 500);
        $cold = new ZitadelAuth($this->config(), $this->http(), new ZitadelMemoryCache(clock: $this->clock), new ZitadelAuthOptions(sessionSource: $this->storedSource(), clock: $this->clock));

        $redirect = $cold->logout->start($this->request($login->cookies), new ZitadelLogoutStartOptions('/bye'));

        self::assertSame('/bye', $redirect->location->toString());
        self::assertSame(0, $redirect->cookies[0]->maxAge);
    }

    #[TestWith(['JWT'], 'a JWT')]
    #[TestWith(['logout+jwt'], 'a logout token')]
    public function testAMessageOfTypeEndsTheSession(string $type): void
    {
        $receiver = $this->receiver();
        $token = $this->issuer->sign(
            ['aud' => self::CLIENT, 'jti' => 'j1', 'sid' => 'sid-1', 'events' => [self::EVENT => new \stdClass()]],
            $this->clock->now()->getTimestamp(),
            $type,
        );

        self::assertSame(200, $receiver->receive($this->post($token))->getStatusCode());
        self::assertNull($this->store->read(new ZitadelSessionId('local')));
    }

    /** @param \Closure(string): string $change */
    private function refusesAChangedState(\Closure $change): void
    {
        $auth = $this->stored();
        $login = $this->logIn($auth);
        $redirect = $auth->logout->start($this->request($login->cookies), new ZitadelLogoutStartOptions('/goodbye', revokeTokens: true));
        parse_str((string) $redirect->location->getRawQuery(), $query);
        self::assertIsString($query['state'] ?? null);

        $this->expectException(ZitadelCallbackInvalidException::class);
        $auth->logout->finish($this->request($redirect->cookies, ['state' => $change($query['state'])]));
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('startWithoutSessionAndForeignReturnCases')]
    public function testStartWithoutSessionAndForeignReturn(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function startWithoutSessionAndForeignReturnCases(): iterable
    {
        yield 'drops a foreign return address' => [static function (self $t): void {
            $redirect = $t->auth()->logout->start($t->request(), new ZitadelLogoutStartOptions('https://evil.example.com'));

            self::assertSame('/', $redirect->location->toString());
            self::assertSame([], $redirect->cookies);
        }];
        yield 'keeps the tokens by default' => [static function (self $t): void {
            self::assertFalse(new ZitadelLogoutStartOptions()->revokeTokens);
        }];
        yield 'refuses a callback that it did not start' => [static function (self $t): void {
            $t->expectException(ZitadelCallbackInvalidException::class);
            $t->auth()->logout->finish($t->request(query: ['state' => 'x']));
        }];
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('backChannelCases')]
    public function testBackChannel(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function backChannelCases(): iterable
    {
        yield 'an access token' => [static function (self $t): void {
            $token = $t->issuer->sign(['aud' => 'https://api', 'sub' => 'u'], $t->clock->now()->getTimestamp());

            self::assertSame(400, $t->receiver()->receive($t->post($token))->getStatusCode());
        }];
        yield 'nonsense' => [static function (self $t): void {
            self::assertSame(400, $t->receiver()->receive($t->post('nonsense'))->getStatusCode());
        }];
        yield 'a form body over the limit' => [static function (self $t): void {
            $token = $t->issuer->sign(
                ['aud' => self::CLIENT, 'jti' => 'j2', 'sid' => 'sid-1', 'events' => [self::EVENT => new \stdClass()]],
                $t->clock->now()->getTimestamp(),
                'logout+jwt',
            );
            $request = new ServerRequest('POST', 'https://app.example.com/auth/backchannel-logout', [], 'logout_token=' . $token . '&pad=' . str_repeat('a', 1_048_577));

            self::assertSame(400, $t->receiver()->receive($request)->getStatusCode());
        }];
        yield 'a nonce' => [static function (self $t): void {
            $receiver = $t->receiver();

            self::assertSame(400, $receiver->receive($t->message(['nonce' => 'n']))->getStatusCode());
            self::assertNotNull($t->store->read(new ZitadelSessionId('local')));
        }];
        yield 'no event' => [static function (self $t): void {
            $receiver = $t->receiver();

            $response = $receiver->receive($t->message(['events' => []]));
            self::assertSame(400, $response->getStatusCode());
            self::assertSame('', (string) $response->getBody());
            self::assertSame(400, $receiver->receive($t->message(['events' => [self::EVENT => []]]))->getStatusCode());
            self::assertNotNull($t->store->read(new ZitadelSessionId('local')));
        }];
        yield 'another audience' => [static function (self $t): void {
            $receiver = $t->receiver();

            self::assertSame(400, $receiver->receive($t->message(['aud' => 'other']))->getStatusCode());
            self::assertNotNull($t->store->read(new ZitadelSessionId('local')));
        }];
        yield 'no id' => [static function (self $t): void {
            $receiver = $t->receiver();

            self::assertSame(400, $receiver->receive($t->message(['jti' => null]))->getStatusCode());
            self::assertNotNull($t->store->read(new ZitadelSessionId('local')));
        }];
        yield 'an event that is no object' => [static function (self $t): void {
            $receiver = $t->receiver();

            self::assertSame(400, $receiver->receive($t->message(['events' => [self::EVENT => 'yes']]))->getStatusCode());
            self::assertNotNull($t->store->read(new ZitadelSessionId('local')));
        }];
        yield 'no subject' => [static function (self $t): void {
            $receiver = $t->receiver();

            self::assertSame(400, $receiver->receive($t->message(['sid' => null]))->getStatusCode());
            self::assertNotNull($t->store->read(new ZitadelSessionId('local')));
        }];
        yield 'a message ends the session' => [static function (self $t): void {
            $receiver = $t->receiver();

            self::assertSame(200, $receiver->receive($t->message([]))->getStatusCode());
            self::assertNull($t->store->read(new ZitadelSessionId('local')));
        }];
        yield 'a message counts once' => [static function (self $t): void {
            $receiver = $t->receiver();
            $message = $t->message([]);
            $receiver->receive($message);

            self::assertSame(400, $receiver->receive($message)->getStatusCode());
        }];
        yield 'a message is accepted only once, also with a long life' => [static function (self $t): void {
            $receiver = $t->receiver();
            $message = $t->message(['exp' => $t->clock->now()->getTimestamp() + 3 * 86_400]);
            self::assertSame(200, $receiver->receive($message)->getStatusCode());
            $t->clock->advance(2 * 86_400);

            self::assertSame(400, $receiver->receive($message)->getStatusCode());
        }];
        yield 'a store that fails gives 503 and the message counts later' => [static function (self $t): void {
            $receiver = $t->receiver();
            $failing = new ZitadelBackChannelReceiver(
                $t->auth()->services,
                new ZitadelKeySet(new ZitadelDiscovery($t->issuer->issuer, $t->http(), $t->cache, clock: $t->clock), $t->http(), $t->cache),
                new class implements ZitadelSessionIndexInterface {
                    #[\Override]
                    public function deleteByUser(ZitadelUserId $id): void
                    {
                        throw new \RuntimeException('down');
                    }

                    #[\Override]
                    public function deleteByServerSession(ZitadelServerSessionId $id): void
                    {
                        throw new \RuntimeException('down');
                    }
                },
                $t->issuer->issuer,
                new ZitadelClientId(self::CLIENT),
                ZitadelStandardAlgorithms::all(),
            );
            $message = $t->message([]);

            self::assertSame(503, $failing->receive($message)->getStatusCode());
            self::assertSame(200, $receiver->receive($message)->getStatusCode());
        }];
        yield 'of two deliveries at one time, one is accepted' => [static function (self $t): void {
            $message = $t->message([]);
            $index = new class implements ZitadelSessionIndexInterface {
                /** @var (\Closure(): int)|null */
                public ?\Closure $meanwhile = null;

                public ?int $second = null;

                #[\Override]
                public function deleteByUser(ZitadelUserId $id): void {}

                #[\Override]
                public function deleteByServerSession(ZitadelServerSessionId $id): void
                {
                    $again = $this->meanwhile;
                    $this->meanwhile = null;
                    if ($again !== null) {
                        $this->second = $again();
                    }
                }
            };
            $receiver = new ZitadelBackChannelReceiver(
                $t->auth()->services,
                new ZitadelKeySet(new ZitadelDiscovery($t->issuer->issuer, $t->http(), $t->cache, clock: $t->clock), $t->http(), $t->cache),
                $index,
                $t->issuer->issuer,
                new ZitadelClientId(self::CLIENT),
                ZitadelStandardAlgorithms::all(),
            );
            $index->meanwhile = static fn(): int => $receiver->receive($message)->getStatusCode();

            self::assertSame(400, $receiver->receive($message)->getStatusCode());
            self::assertSame(200, $index->second);
        }];
        yield 'only a POST' => [static function (self $t): void {
            self::assertSame(405, $t->receiver()->receive($t->request())->getStatusCode());
        }];
        yield 'only the named sessions end' => [static function (self $t): void {
            $t->receiver();
            foreach (['1' => 'a', '2' => 'b'] as $id => $server) {
                $t->store->create(new ZitadelUserSessionRecord(new ZitadelSessionId((string) $id), new ZitadelUserId('u'), 'd', PHP_INT_MAX, new ZitadelServerSessionId($server)));
            }
            new ZitadelLogoutTarget(new ZitadelUserId('u'), new ZitadelServerSessionId('a'))->end($t->store);

            self::assertNull($t->store->read(new ZitadelSessionId('1')));
            self::assertNotNull($t->store->read(new ZitadelSessionId('2')));
        }];
        yield 'a target names somebody' => [static function (self $t): void {
            $t->expectException(ZitadelTokenInvalidException::class);
            new ZitadelLogoutTarget();
        }];
    }

    public function testALogoutMessageIsMarkedUnderTheSharedReplayKey(): void
    {
        $this->receiver()->receive($this->message([]));

        self::assertNotNull($this->cache->get('zitadel:replay:logout:' . Base64Url::encode(hash('sha256', $this->issuer->issuer->value . "\n" . 'j1', true))));
    }

    public function testAnOversizedLogoutTokenIsRefused(): void
    {
        $receiver = $this->receiver();

        self::assertSame(400, $receiver->receive($this->message(['padding' => str_repeat('a', 1024 * 1024)]))->getStatusCode());
        self::assertNotNull($this->store->read(new ZitadelSessionId('local')));
    }

    public function testBackChannelNeedsAnIndex(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        $this->auth()->logout->backChannel();
    }

    /** @return iterable<string, array{string}> */
    public static function shared(): iterable
    {
        foreach (self::logoutVectors()['cases'] as $case) {
            yield $case['name'] => [$case['name']];
        }
    }

    #[DataProvider('shared')]
    public function testLogoutVectors(string $name): void
    {
        foreach (self::logoutVectors()['cases'] as $case) {
            if ($case['name'] !== $name) {
                continue;
            }
            $issuer = new ZitadelIssuer(self::logoutVectors()['issuer']);
            $clock = new ZitadelFixedClock(new \DateTimeImmutable('@' . self::logoutVectors()['now']));
            $http = ZitadelHttpClient::from(new ZitadelScriptedTransport(static fn(): Response => new Response()), $this->factory);
            $cache = new ZitadelMemoryCache(clock: $clock);
            $services = new ZitadelServices($http, $clock, new \Random\Engine\Secure(), $cache, new ZitadelFileLocker(), new NullLogger());
            $keys = new ZitadelKeySet(
                new ZitadelDiscovery($issuer, $http, $cache),
                $http,
                $cache,
                [],
                array_map(
                    ZitadelPublicKey::fromJwk(...),
                    self::logoutVectors()['jwks']['keys'],
                ),
            );
            $receiver = new ZitadelBackChannelReceiver($services, $keys, new ZitadelMemoryStore(), $issuer, new ZitadelClientId(self::logoutVectors()['clientId']), ZitadelStandardAlgorithms::all());

            self::assertSame($case['accepted'] === true ? 200 : 400, $receiver->receive($this->post($case['token']))->getStatusCode());
        }
    }

    public function testTheSameLogoutTokenIdIsAcceptedUnderTwoIssuers(): void
    {
        $other = $this->otherIssuer();
        $http = ZitadelHttpClient::from($other, $this->factory);
        $keys = new ZitadelKeySet(new ZitadelDiscovery($other->issuer, $http, $this->cache, clock: $this->clock), $http, $this->cache);
        $otherReceiver = new ZitadelBackChannelReceiver($this->auth()->services, $keys, new ZitadelMemoryStore(), $other->issuer, new ZitadelClientId(self::CLIENT), ZitadelStandardAlgorithms::all());
        $token = $other->sign(
            ['aud' => self::CLIENT, 'jti' => 'j1', 'sid' => 'sid-1', 'events' => [self::EVENT => new \stdClass()]],
            $this->clock->now()->getTimestamp(),
            'logout+jwt',
        );

        self::assertSame(200, $this->receiver()->receive($this->message([]))->getStatusCode());
        self::assertSame(200, $otherReceiver->receive($this->post($token))->getStatusCode());
    }

    private function stored(): ZitadelAuth
    {
        $this->store = new ZitadelMemoryStore();

        return $this->auth(new ZitadelAuthOptions(sessionSource: $this->storedSource(), clock: $this->clock));
    }

    private function storedSource(): ZitadelStoredSession
    {
        $config = $this->config();
        self::assertNotNull($config->lifetime);

        return new ZitadelStoredSession($this->store, new ZitadelSealer($config->secrets), $config->lifetime, $this->clock, true);
    }

    /** @return list<string> */
    private function revoked(): array
    {
        $tokens = [];
        foreach ($this->issuer->requests as $request) {
            if ($request->getUri()->getPath() === '/revoke') {
                parse_str((string) $request->getBody(), $form);
                $tokens[] = is_string($form['token'] ?? null) ? $form['token'] : '';
            }
        }

        return $tokens;
    }

    private function receiver(): ZitadelBackChannelReceiver
    {
        $this->store = new ZitadelMemoryStore();
        $this->store->create(new ZitadelUserSessionRecord(new ZitadelSessionId('local'), new ZitadelUserId('u'), 'd', PHP_INT_MAX, new ZitadelServerSessionId('sid-1')));
        $keys = new ZitadelKeySet(new ZitadelDiscovery($this->issuer->issuer, $this->http(), $this->cache, clock: $this->clock), $this->http(), $this->cache);

        return new ZitadelBackChannelReceiver($this->auth()->services, $keys, $this->store, $this->issuer->issuer, new ZitadelClientId(self::CLIENT), ZitadelStandardAlgorithms::all());
    }

    /** @param array<string, mixed> $claims */
    private function message(array $claims): ServerRequestInterface
    {
        return $this->post($this->issuer->sign(
            [...['aud' => self::CLIENT, 'jti' => 'j1', 'sid' => 'sid-1', 'events' => [self::EVENT => new \stdClass()]], ...$claims],
            $this->clock->now()->getTimestamp(),
            'logout+jwt',
        ));
    }

    private function post(string $token): ServerRequestInterface
    {
        return new ServerRequest('POST', 'https://app.example.com/auth/backchannel-logout')
            ->withParsedBody(['logout_token' => $token]);
    }

    /** @param array<string, mixed> $header */
    #[TestWith([['typ' => 'application/logout+jwt'], 200], 'the media type')]
    #[TestWith([['typ' => 'Logout+JWT'], 200], 'a type in another case')]
    #[TestWith([[], 200], 'no type')]
    #[TestWith([['typ' => null], 400], 'a null type')]
    #[TestWith([['typ' => 5], 400], 'a type that is a number')]
    public function testTheTypeOfALogoutToken(array $header, int $status): void
    {
        $now = $this->clock->now()->getTimestamp();
        $claims = [
            'iss' => $this->issuer->issuer->value, 'aud' => self::CLIENT, 'jti' => 'typed', 'sid' => 'sid-1',
            'iat' => $now, 'exp' => $now + 60, 'events' => [self::EVENT => new \stdClass()],
        ];
        $token = ZitadelJwt::sign($this->issuer->signer, $claims, $header);

        self::assertSame($status, $this->receiver()->receive($this->post($token))->getStatusCode());
    }

    public function testAHostedLogoutClearsTheCookieWhenTheServerIsDown(): void
    {
        $this->override = static fn(): ResponseInterface => self::json(500, []);
        $redirect = $this->hostedAuth()->logout->start($this->browse('POST', '/auth/logout', [self::OWN => 'live', self::SHARED => 'live']));

        self::assertSame('/', $redirect->location->toRawString());
        self::assertSame([self::OWN], array_map(static fn(ZitadelCookie $c): string => $c->name, $redirect->cookies));
    }

    public function testAHostedLogoutNeedsNoClientID(): void
    {
        $auth = new ZitadelAuth(
            new ZitadelAuthConfig(self::SERVER),
            $this->transportHttp(),
            $this->cache,
            new ZitadelAuthOptions(clock: $this->clock, sessionSource: $this->source()),
        );
        $redirect = $auth->logout->start($this->browse('POST', '/auth/logout', [self::OWN => 'live', self::SHARED => 'live']));

        self::assertSame('/', $redirect->location->toRawString());
        self::assertSame([self::OWN, self::SHARED], array_map(static fn(ZitadelCookie $c): string => $c->name, $redirect->cookies));
    }

    public function testLogoutOnlyReturnsToThisSite(): void
    {
        // A form of another origin cannot log the user out.
        foreach (['https://evil.example.com' => 403, 'http://app.example.com' => 403, 'https://APP.example.com:443' => 303] as $origin => $status) {
            $form = $this->request(method: 'POST', path: '/auth/logout')->withHeader('Origin', $origin);
            self::assertSame($status, $this->auth()->routes()->handle($form)->getStatusCode(), $origin);
        }
        $values = [
            '/orders?page=2' => '/orders?page=2', '/' => '/', '//evil.example.com' => '/',
            '/\\evil.example.com' => '/', '/%2F%2Fevil.example.com' => '/', '/%5Cevil.example.com' => '/',
            'https://evil.example.com/a' => '/', 'javascript:alert(1)' => '/', 'orders' => '/',
            'https://app.example.com/orders' => '/orders',
        ];
        foreach ($values as $value => $wanted) {
            $redirect = $this->auth()->logout->start($this->request(), new ZitadelLogoutStartOptions($value));

            self::assertSame($wanted, $redirect->location->toString(), $value);
        }
    }
}
