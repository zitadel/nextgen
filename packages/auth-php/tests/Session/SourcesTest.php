<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Session;

use Nyholm\Psr7\Response;
use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\Attributes\DataProvider;
use Psr\Http\Message\ResponseInterface;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelLoginRequiredException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Failure\ZitadelSessionTooLargeException;
use Zitadel\Auth\Identifier\ZitadelProjectId;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelServerSessionId;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Session\ZitadelCookie;
use Zitadel\Auth\Session\ZitadelCookieSession;
use Zitadel\Auth\Session\ZitadelHostedSession;
use Zitadel\Auth\Session\ZitadelMemoryStore;
use Zitadel\Auth\Session\ZitadelStoredSession;
use Zitadel\Auth\Session\ZitadelUserSessionRecord;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Tests\HostedFixture;
use Zitadel\Auth\Tests\Vectors;

final class SourcesTest extends SessionTestCase
{
    use HostedFixture;

    private const string NAME = '__Host-zitadel-session';

    #[DataProvider('cookieRoundTripCases')]
    public function testCookieRoundTrip(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function cookieRoundTripCases(): iterable
    {
        yield 'one sealed cookie' => [static function (self $t): void {
            $source = $t->cookieSource();
            $api = new ZitadelResourceUrl('https://api.test');
            $login = $t->session();
            $cookies = $source->save($login->withResource($api, new ZitadelProjectId('287456'))->withResourceTokens($api, $login->tokens));
            // The cookie, and the nine parts that an earlier login may have left.
            self::assertCount(10, $cookies);
            self::assertSame(self::NAME, $cookies[0]->name);
            self::assertSame(array_fill(0, 9, ''), array_map(static fn(ZitadelCookie $c): string => $c->value, array_slice($cookies, 1)));
            self::assertStringNotContainsString('access-old', $cookies[0]->value);
        }];
        yield 'its attributes' => [static function (self $t): void {
            $source = $t->cookieSource();
            $api = new ZitadelResourceUrl('https://api.test');
            $login = $t->session();
            $cookies = $source->save($login->withResource($api, new ZitadelProjectId('287456'))->withResourceTokens($api, $login->tokens));
            $response = ZitadelCookie::apply([$cookies[0]], new Response());
            self::assertStringContainsString('; Path=/; Max-Age=14400; HttpOnly; Secure; SameSite=Lax', $response->getHeaderLine('Set-Cookie'));
        }];
        yield 'loads the session' => [static function (self $t): void {
            $source = $t->cookieSource();
            $api = new ZitadelResourceUrl('https://api.test');
            $login = $t->session();
            $cookies = $source->save($login->withResource($api, new ZitadelProjectId('287456'))->withResourceTokens($api, $login->tokens));
            $session = $source->load($t->request($cookies));
            self::assertNotNull($session);
            self::assertSame('ada', $session->userId->value);
            self::assertSame('287456', ($session->resourceProjects[$api->value] ?? null)?->value);
            self::assertSame('access-old', $session->accessTokenFor($api)->reveal());
        }];
        yield 'a dump holds no token' => [static function (self $t): void {
            $source = $t->cookieSource();
            $api = new ZitadelResourceUrl('https://api.test');
            $login = $t->session();
            $cookies = $source->save($login->withResource($api, new ZitadelProjectId('287456'))->withResourceTokens($api, $login->tokens));
            $session = $source->load($t->request($cookies));
            self::assertNotNull($session);
            self::assertStringNotContainsString('access-old', print_r($session, true));
        }];
        yield 'no token for another API' => [static function (self $t): void {
            $source = $t->cookieSource();
            $api = new ZitadelResourceUrl('https://api.test');
            $login = $t->session();
            $cookies = $source->save($login->withResource($api, new ZitadelProjectId('287456'))->withResourceTokens($api, $login->tokens));
            $session = $source->load($t->request($cookies));
            self::assertNotNull($session);
            $t->expectException(ZitadelLoginRequiredException::class);
            $session->accessTokenFor(new ZitadelResourceUrl('https://other.test'));
        }];
        yield 'a cleared cookie and plain loopback' => [static function (): void {
            $response = ZitadelCookie::apply([new ZitadelCookie('__Host-a', 'v', 60), new ZitadelCookie('b', '', -1, false)], new Response());
            self::assertSame(
                ['__Host-a=v; Path=/; Max-Age=60; HttpOnly; Secure; SameSite=Lax', 'b=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax'],
                $response->getHeader('Set-Cookie'),
            );
        }];
        yield 'reads a cookie by its name' => [static function (): void {
            self::assertSame('v', ZitadelCookie::read(new ServerRequest('GET', '/')->withCookieParams(['a' => 'v']), 'a'));
        }];
        yield 'a missing cookie' => [static function (): void {
            self::assertNull(ZitadelCookie::read(new ServerRequest('GET', '/'), 'a'));
        }];
    }

    #[DataProvider('cookieChunksAndLimitCases')]
    public function testCookieChunksAndLimit(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function cookieChunksAndLimitCases(): iterable
    {
        yield 'splits a large session' => [static function (self $t): void {
            $source = $t->cookieSource();
            $cookies = $source->save($t->session(claims: ['x' => str_repeat('a', 9000)]));
            $names = array_map(static fn(ZitadelCookie $c): string => $c->name, $cookies);
            self::assertSame(self::NAME . '.1', $names[0]);
            self::assertContains(self::NAME . '.3', $names);
        }];
        yield 'joins the chunks' => [static function (self $t): void {
            $source = $t->cookieSource();
            $cookies = $source->save($t->session(claims: ['x' => str_repeat('a', 9000)]));
            $session = $source->load($t->request($cookies));
            self::assertNotNull($session);
            self::assertSame(9000, strlen($session->claims->string('x') ?? ''));
        }];
        yield 'clears every chunk' => [static function (self $t): void {
            $source = $t->cookieSource();
            $cookies = $source->save($t->session(claims: ['x' => str_repeat('a', 9000)]));
            $session = $source->load($t->request($cookies));
            self::assertNotNull($session);
            $cleared = $source->end($session);
            self::assertCount(count($cookies), $cleared);
            self::assertSame([0], array_unique(array_map(static fn(ZitadelCookie $c): ?int => $c->maxAge, $cleared)));
        }];
        yield 'refuses a session that is too large' => [static function (self $t): void {
            $t->expectException(ZitadelSessionTooLargeException::class);
            $t->cookieSource()->save($t->session(claims: ['x' => str_repeat('a', 40_000)]));
        }];
    }

    #[DataProvider('cookieEndsCases')]
    public function testCookieEnds(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function cookieEndsCases(): iterable
    {
        yield 'idle too long' => [static function (self $t): void {
            $cookies = $t->cookieSource()->save($t->session());
            $later = new ZitadelFixedClock($t->clock->now()->getTimestamp() + 3600);
            $ended = new ZitadelCookieSession($t->sealer(), $t->lifetime(), $later);
            self::assertNull($ended->load($t->request($cookies)));
        }];
        yield 'older than the maximum' => [static function (self $t): void {
            $cookies = $t->cookieSource()->save($t->session());
            $later = new ZitadelFixedClock($t->clock->now()->getTimestamp() + 5 * 3600);
            $ended = new ZitadelCookieSession($t->sealer(), $t->lifetime(), $later);
            self::assertNull($ended->load($t->request($cookies)));
        }];
        yield 'a changed value' => [static function (self $t): void {
            $source = $t->cookieSource();
            $cookies = $source->save($t->session());
            $tampered = new ZitadelCookie(self::NAME, 'AQAB' . substr($cookies[0]->value, 4), 60);
            self::assertNull($source->load($t->request([$tampered])));
        }];
        yield 'a forged value' => [static function (self $t): void {
            self::assertNull($t->cookieSource()->load($t->request([new ZitadelCookie(self::NAME, 'forged', 60)])));
        }];
    }

    #[DataProvider('storedSessionCases')]
    public function testStoredSession(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function storedSessionCases(): iterable
    {
        yield 'a short cookie and a sealed record' => [static function (self $t): void {
            $store = new ZitadelMemoryStore();
            $source = new ZitadelStoredSession($store, $t->sealer(), $t->lifetime(), $t->clock);
            $login = $t->session();
            $cookies = $source->save($login);
            self::assertLessThan(200, strlen($cookies[0]->value));
            $record = $store->read($login->id);
            self::assertNotNull($record);
            self::assertStringNotContainsString('access-old', $record->data);
        }];
        yield 'loads the session' => [static function (self $t): void {
            $store = new ZitadelMemoryStore();
            $source = new ZitadelStoredSession($store, $t->sealer(), $t->lifetime(), $t->clock);
            $login = $t->session();
            $cookies = $source->save($login);
            self::assertNotNull($source->load($t->request($cookies)));
        }];
        yield 'deleted by the server session' => [static function (self $t): void {
            $store = new ZitadelMemoryStore();
            $source = new ZitadelStoredSession($store, $t->sealer(), $t->lifetime(), $t->clock);
            $login = $t->session();
            $cookies = $source->save($login);
            $store->deleteByServerSession(new ZitadelServerSessionId('z1'));
            self::assertNull($source->load($t->request($cookies)));
        }];
        yield 'a deleted session does not come back' => [static function (self $t): void {
            $store = new ZitadelMemoryStore();
            $source = new ZitadelStoredSession($store, $t->sealer(), $t->lifetime(), $t->clock);
            $login = $t->session();
            $cookies = $source->save($login);
            $session = $source->load($t->request($cookies));
            self::assertNotNull($session);
            $store->deleteByServerSession(new ZitadelServerSessionId('z1'));
            $t->expectException(ZitadelLoginRequiredException::class);
            $source->save($session);
        }];
        yield 'a record keeps its values' => [static function (): void {
            $store = new ZitadelMemoryStore();
            $first = new ZitadelUserSessionRecord(new ZitadelSessionId('1'), new ZitadelUserId('u'), 'sealed', 9);
            self::assertSame(
                ['1', 'u', 'sealed', 9, null],
                [$first->id->value, $first->userId->value, $first->data, $first->expiresAt, $first->serverSessionId],
            );
        }];
        yield 'no update of a missing record' => [static function (): void {
            $store = new ZitadelMemoryStore();
            $first = new ZitadelUserSessionRecord(new ZitadelSessionId('1'), new ZitadelUserId('u'), 'sealed', 9);
            self::assertFalse($store->updateIfPresent($first));
        }];
        yield 'updates a record that is there' => [static function (): void {
            $store = new ZitadelMemoryStore();
            $first = new ZitadelUserSessionRecord(new ZitadelSessionId('1'), new ZitadelUserId('u'), 'sealed', 9);
            $store->create($first);
            self::assertTrue($store->updateIfPresent($first));
        }];
        yield 'deleted by the user' => [static function (): void {
            $store = new ZitadelMemoryStore();
            $first = new ZitadelUserSessionRecord(new ZitadelSessionId('1'), new ZitadelUserId('u'), 'sealed', 9);
            $store->create($first);
            $store->deleteByUser(new ZitadelUserId('u'));
            self::assertNull($store->read($first->id));
        }];
    }

    public function testAHostedSessionNeedsItsSettings(): void
    {
        $source = new ZitadelHostedSession(new ZitadelProjectId('abc'), new ZitadelSecret('s'), $this->transportHttp(), $this->clock);
        try {
            $source->load($this->browse('GET', '/', [self::OWN => 'live']));
            self::fail('There is no server to ask.');
        } catch (ZitadelConfigInvalidException $e) {
            self::assertStringContainsString('sessionSource', $e->getMessage());
        }
        $this->expectException(ZitadelConfigInvalidException::class);
        self::fail('Accepted: ' . new ZitadelHostedSession(new ZitadelProjectId(''), new ZitadelSecret('s'), $this->transportHttp(), $this->clock)->cookieName);
    }

    /** @param array<string, mixed> $case */
    #[DataProvider('probes')]
    public function testProbeVectors(array $case): void
    {
        $this->override = static fn(): ResponseInterface => self::json(Vectors::number($case['status']), $case['body']);
        try {
            [$session, $cookies] = $this->source()->probe($this->browse('GET', '/', [self::OWN => 'tok']));
            $verdict = match (true) {
                $session !== null => 'live',
                $cookies !== [] => 'refused',
                default => 'anonymous',
            };
        } catch (ZitadelServerUnavailableException) {
            $verdict = 'undecided';
        }

        self::assertSame($case['verdict'], $verdict);
        self::assertSame(self::ME, $this->sent()->getUri()->getPath());
        self::assertSame(self::SHARED . '=tok', $this->sent()->getHeaderLine('Cookie'));
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function probes(): iterable
    {
        yield from Vectors::cases('hosted', 'probe');
    }

    public function testAServerThatIsNotReachedDecidesNothing(): void
    {
        $this->server()->failNext(1);
        $this->expectException(ZitadelServerUnavailableException::class);

        self::fail('Decided: ' . count($this->source()->probe($this->browse('GET', '/', [self::OWN => 'live']))));
    }

    public function testAHostedSessionNamesItsUser(): void
    {
        $session = $this->source()->load($this->browse('GET', '/', [self::OWN => 'live']));

        self::assertSame('ada', $session?->userId->value);
        self::assertSame('ada@example.com', $session->identifier);
        self::assertSame('email', $session->identifierProperty);
        self::assertSame('Ada', $session->display);
    }

    public function testASessionOfAnotherProjectIsAskedOnce(): void
    {
        $source = $this->source();
        $request = $this->browse('GET', '/', [self::SHARED => 'other']);

        self::assertNull($source->load($request));
        self::assertNull($source->load($request));
        self::assertCount(1, $this->server()->requests);
    }

    public function testASharedSessionIsCopiedToTheCookieOfTheApplication(): void
    {
        $this->override = fn(): ResponseInterface => self::json(200, [...$this->live(), 'expires_at' => gmdate('c', $this->clock->now()->getTimestamp() + 60)]);
        [, $cookies] = $this->source()->probe($this->browse('GET', '/', [self::SHARED => 'live']));

        self::assertSame([self::OWN . '=live; Path=/; Max-Age=60; HttpOnly; Secure; SameSite=Lax'], array_map(static fn(ZitadelCookie $c): string => $c->toHeader(), $cookies));
    }

    public function testOnlyARefusedSharedCookieIsCleared(): void
    {
        [, $refused] = $this->source()->probe($this->browse('GET', '/', [self::SHARED => 'ended']));
        [, $foreign] = $this->source()->probe($this->browse('GET', '/', [self::SHARED => 'other']));

        self::assertSame([self::SHARED], array_map(static fn(ZitadelCookie $c): string => $c->name, $refused));
        self::assertSame(0, $refused[0]->maxAge ?? null);
        self::assertSame([], $foreign);
    }

    /** @param array<string, mixed> $case */
    #[DataProvider('cookieNameCases')]
    public function testCookieNameVectors(array $case): void
    {
        $source = new ZitadelHostedSession(new ZitadelProjectId(Vectors::text($case['project'])), new ZitadelSecret('s'), $this->transportHttp(), $this->clock)
            ->forServer($this->issuer->issuer, $case['secure'] === true);

        self::assertSame([$case['name'], $case['shared']], $source->cookieNames($this->browse()));
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function cookieNameCases(): iterable
    {
        yield from Vectors::cases('hosted', 'cookieNames');
    }

    public function testTheCookieNameFollowsTheRequest(): void
    {
        $source = $this->source()->with($this->cache, true, false);
        $trusting = $this->source()->with($this->cache, true, true);
        $forwarded = ['X-Forwarded-Proto' => 'https', 'X-Forwarded-Host' => 'app.example.com'];

        self::assertSame('zitadel_session_abc', $source->cookieNames($this->browse('GET', 'http://localhost:3000/'))[0]);
        self::assertSame(self::OWN, $source->cookieNames($this->browse('GET', 'http://app.example.com/'))[0]);
        self::assertSame('zitadel_session_abc', $source->cookieNames($this->browse('GET', 'http://127.0.0.1/', headers: $forwarded))[0]);
        self::assertSame(self::OWN, $trusting->cookieNames($this->browse('GET', 'http://127.0.0.1/', headers: $forwarded))[0]);
    }

    public function testSignOutEndsTheSessionWithItsCsrfToken(): void
    {
        $cookies = $this->source()->signOut($this->browse('POST', '/', [self::OWN => 'live']));

        self::assertSame(0, $cookies[0]->maxAge ?? null);
        self::assertSame(self::ME . '/csrf', $this->sent(0)->getUri()->getPath());
        self::assertSame('DELETE', $this->sent()->getMethod());
        self::assertSame('csrf', $this->sent()->getHeaderLine('X-Zitadel-CSRF'));
    }

    public function testSignOutRetiresTheSharedSessionOfTheProject(): void
    {
        $names = static fn(array $cookies): array => array_column($cookies, 'name');
        $source = $this->source();

        self::assertSame([self::SHARED], $names($source->signOut($this->browse('POST', '/', [self::SHARED => 'live']))));
        self::assertSame('DELETE', $this->sent()->getMethod());
        self::assertSame([self::SHARED], $names($source->signOut($this->browse('POST', '/', [self::SHARED => 'ended']))));
        self::assertSame([], $source->signOut($this->browse('POST', '/', [self::SHARED => 'other'])));
        $jwt = rtrim(strtr(base64_encode('{"alg":"ES256"}'), '+/', '-_'), '=') . '.b.c';
        self::assertSame([], $source->signOut($this->browse('POST', '/', [self::SHARED => $jwt])));
        $this->override = static fn(): ResponseInterface => self::json(500, []);
        self::assertSame([], $source->signOut($this->browse('POST', '/', [self::SHARED => 'live'])));
    }

    #[DataProvider('cookiePayloads')]
    public function testCookieVectors(mixed $payload): void
    {
        $payload = Json::map($payload) ?? [];
        $source = new ZitadelCookieSession($this->vectorSealer('cookie'), $this->lifetime(), new ZitadelFixedClock(Vectors::number($payload['now'])));
        $session = $source->load($this->request([new ZitadelCookie(self::NAME, Vectors::text($payload['sealed']), 60)]));

        self::assertNotNull($session);
        self::assertSame('ada', $session->userId->value);
        self::assertSame('acme', $session->team?->value);
        self::assertSame('access-1', $session->tokens->accessToken->reveal());
        self::assertSame('refresh-1', ($session->resources['https://api.example.com'] ?? null)?->refreshToken?->reveal());
    }

    /** @return iterable<string, array{mixed}> */
    public static function cookiePayloads(): iterable
    {
        foreach (Vectors::cases('cookie', 'payloads') as $name => [$payload]) {
            if (($payload['name'] ?? $payload['purpose']) === 'session') {
                yield 'the session: ' . $name => [$payload];
            }
        }
    }

    #[DataProvider('payloadsAndChunks')]
    public function testCookieVectorPayloadsAndChunks(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function payloadsAndChunks(): iterable
    {
        foreach (Vectors::cases('cookie', 'payloads') as $name => [$payload]) {
            yield 'the clear form: ' . $name => [static function (self $t) use ($payload): void {
                $plain = $t->vectorSealer('cookie')->open(Vectors::text($payload['purpose']), Vectors::text($payload['sealed']));
                self::assertEquals($payload['json'], json_decode($plain, true));
            }];
        }
        yield 'a large session is split' => [static function (self $t): void {
            $chunk = Vectors::number(Vectors::file('cookie')['chunkSize']);
            $cookies = $t->cookieSource()->save($t->session(claims: ['large' => str_repeat('x', 2 * $chunk)]));
            self::assertGreaterThanOrEqual(3, count($cookies));
            self::assertSame($chunk, strlen($cookies[0]->value));
            self::assertSame(self::NAME . '.1', $cookies[0]->name);
        }];
        yield 'too many chunks' => [static function (self $t): void {
            $file = Vectors::file('cookie');
            $t->expectException(ZitadelSessionTooLargeException::class);
            $t->cookieSource()->save($t->session(claims: ['large' => str_repeat('x', Vectors::number($file['chunkSize']) * Vectors::number($file['maxChunks']))]));
        }];
    }

    #[DataProvider('resourceVectorSessionCases')]
    public function testResourceVectorSession(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure}> */
    public static function resourceVectorSessionCases(): iterable
    {
        yield 'lists each resource of the login' => [static function (self $t): void {
            $sealer = $t->vectorSealer('resources');
            $payload = null;
            $label = '';
            foreach (Vectors::cases('resources', 'payloads') as $name => [$entry]) {
                $payload = $entry;
                $label = $name;
                break;
            }
            self::assertNotNull($payload);
            $source = new ZitadelCookieSession($sealer, $t->lifetime(), new ZitadelFixedClock(Vectors::number($payload['now'])));
            $session = $source->load($t->request([new ZitadelCookie(self::NAME, Vectors::text($payload['sealed']), 60)]));
            self::assertNotNull($session);
            self::assertCount(3, $session->resources);
            self::assertArrayHasKey('https://calendar.example.com', $session->resources);
            self::assertNull($session->resources['https://calendar.example.com']);
            Vectors::passed($label);
        }];
        yield 'keeps the project of a resource' => [static function (self $t): void {
            $sealer = $t->vectorSealer('resources');
            $payload = null;
            $label = '';
            foreach (Vectors::cases('resources', 'payloads') as $name => [$entry]) {
                $payload = $entry;
                $label = $name;
                break;
            }
            self::assertNotNull($payload);
            $source = new ZitadelCookieSession($sealer, $t->lifetime(), new ZitadelFixedClock(Vectors::number($payload['now'])));
            $session = $source->load($t->request([new ZitadelCookie(self::NAME, Vectors::text($payload['sealed']), 60)]));
            self::assertNotNull($session);
            self::assertSame('287456', ($session->resourceProjects['https://payroll.example.com'] ?? null)?->value);
            Vectors::passed($label);
        }];
        yield 'saves them as they were' => [static function (self $t): void {
            $sealer = $t->vectorSealer('resources');
            $payload = null;
            $label = '';
            foreach (Vectors::cases('resources', 'payloads') as $name => [$entry]) {
                $payload = $entry;
                $label = $name;
                break;
            }
            self::assertNotNull($payload);
            $source = new ZitadelCookieSession($sealer, $t->lifetime(), new ZitadelFixedClock(Vectors::number($payload['now'])));
            $session = $source->load($t->request([new ZitadelCookie(self::NAME, Vectors::text($payload['sealed']), 60)]));
            self::assertNotNull($session);
            $saved = $source->save($session);
            $plain = json_decode($sealer->open(Vectors::text($payload['name']), $saved[0]->value), true);
            self::assertIsArray($plain);
            self::assertIsArray($payload['json']);
            self::assertEquals($payload['json']['resources'], $plain['resources']);
            Vectors::passed($label);
        }];
    }

    private function vectorSealer(string $file): ZitadelSealer
    {
        return new ZitadelSealer([new ZitadelSecret(Vectors::text(Vectors::file($file)['secret']))]);
    }
}
