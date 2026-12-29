<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Session;

use Nyholm\Psr7\Response;
use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\Attributes\DataProvider;
use Psr\Http\Message\ResponseInterface;
use Zitadel\Auth\Config\ZitadelLifetime;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelLoginRequiredException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Failure\ZitadelSessionTooLargeException;
use Zitadel\Auth\Identifier\ZitadelIssuer;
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

final class SourcesTest extends SessionTestCase
{
    use HostedFixture;
    private const array RESOURCES = [
        'audience' => [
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
        ],
        'payloads' => [
            [
                'json' => [
                    'id' => 's1',
                    'user_id' => 'ada',
                    'tokens' => [
                        'access_token' => 'access-1',
                        'expires_at' => 1700003600,
                        'refresh_token' => 'refresh-1',
                    ],
                    'resources' => [
                        'https://api.example.com' => [
                            'access_token' => 'access-2',
                            'expires_at' => 1700003600,
                        ],
                        'https://calendar.example.com' => [],
                        'https://payroll.example.com' => [
                            'project' => '287456',
                        ],
                    ],
                    'created_at' => 1700000000,
                    'last_used' => 1700000000,
                ],
                'name' => 'session',
                'now' => 1700000000,
                'purpose' => 'session',
                'sealed' => 'AYdqNb0uu-dJ2dZBHCujumz9OpuAEZ_esZ3J1zmtuGQC4V3Gq_YIigdZgX9WB4jDbx7ekmItdZh7fUWjeeKZIMykfoKglDzNynIFk6pntMR82qQbzyCNulDtuqRZVVqF-JsKhJujZbnxZlmmEvpCwDIqVWV1l-3pRTYw754etN6pZ831TB2Z_wUiFw9svsetOt-HwqMOSxufQqzWLURMo6QtLEkYGVu7iN4xqlhqLY-IPoT-Tx8znBzUvduotZLKAH42Ih488zmv4Bi8UdVc-Zab-tOz900L7a1hxZcIgjJm1sDiVEMiKeOSg3rR4QL06TJvXzHVGaKYVDlJQK2Q-7oBst5sfhiGvdAxMCXeBCZbLjvlQynzioHwvE-D9F3fCNFqs1ATWKWBKN0BBgHmpUR4ezfVYjAYWUMmYgBvRVq_Zd7BBcftTRci7dZqc0Z_fNUWYA8rOqExFSgPNN5FiFHN-R4GF3XEHTMogIjDcwOZ',
            ],
            [
                'json' => [
                    [
                        'state' => 'state-1',
                        'nonce' => 'nonce-1',
                        'verifier' => 'verifier-1',
                        'return_to' => '/home',
                        'created_at' => 1700000000,
                        'resources' => [
                            'https://calendar.example.com',
                            'https://payroll.example.com',
                        ],
                        'projects' => [
                            'https://payroll.example.com' => '287456',
                        ],
                    ],
                ],
                'name' => 'login attempts',
                'now' => 1700000000,
                'purpose' => 'attempt',
                'sealed' => 'AXLntN22yAsJZFqsj0AII_9vcfrxC6Xg0Ft1XGorCjxKz-zJKfpiqobwWJTOyPsowtLEYNU48lebUxwIOw6i4n8WbiHbEDfWO49acFeCisOMMXvulgPQbtrKe61KrCqUdcDGDHZd-0u2qHSSk015n25wul4jYrkodXEQ4rlHXcLG7hbt8X0CNJAdaIBRWAUn_8UHamKFvcyOiM0rpEQI4uS6tYwMJKBnCAcjXSyf4RWptSgrDQ-YiYsbQRh-qn_MGyz7eDWth1o0j9i6d0_rBCCxGy27_a07K5Hb1WyHxtlwJIF7IKp-0xwmFS1gOZj_rBTIjOamiokgqnsIRYfrhs2nkAqK39o',
            ],
        ],
        'secret' => '0123456789abcdef0123456789abcdef',
    ];

    private const array COOKIE = [
        'cases' => [
            [
                'plaintext' => '{"sub":"ada"}',
                'purpose' => 'session',
                'sealed' => 'AUxfJC7N6y0tYWgcSb3-CcspwFhbIwjiGeFetuN_5oAxc0kdjppI1R66',
            ],
            [
                'plaintext' => '',
                'purpose' => 'attempt',
                'sealed' => 'AWZaYLthVHMP27S74jkmp2JMc15BfIuhVG2GCFo',
            ],
        ],
        'secret' => '0123456789abcdef0123456789abcdef',
        'names' => [
            'session' => '__Host-zitadel-session',
            'chunk' => '__Host-zitadel-session.{1..9}',
            'attempt' => '__Host-zitadel-attempt',
            'logout' => '__Host-zitadel-logout',
        ],
        'chunkSize' => 4000,
        'maxChunks' => 9,
        'loopbackDropsPrefix' => true,
        'purposes' => [
            'session',
            'session-id',
            'attempt',
            'logout',
            'renewal',
            'service-token',
            'mcp-question',
            'mcp-client',
            'dpop-nonce',
        ],
        'payloads' => [
            [
                'name' => 'session',
                'purpose' => 'session',
                'now' => 1700000000,
                'sealed' => 'AYnhwmiAynDDpC3TNcsLVpq0RgtqWdrZGPNhlOTGM4OCbvrJ_I57qF6WuitYL4DEm_0jUXjWUANpkWC41R7fbQH1CwDXyxgdM77USQxfE4C08ZM1Y1SwDhGTi2NDdizXScfFNlVtUXsBVf20dlvjdMa9RrswJeRgU0hlC-iI5vatDcjGvwRrLoeUVi2DU3SrjT5Nf0px34dngMOQcNHzsyyvWc94BRBLJV5D85V4TYRH50npnQM7jbIlYyyQEihoF_AnmnjUNzzFcVMyIwy1UKMcE1HcpIUMmNo8U2AXaPLnFiswUE_BRjuYDAkJYoAcu5nykWXtDBCPR5wMK8LFC80mWVwWPkRcVdGW-PDSySguDHrYhcxUq59fsJuFMS5tsVHAyFYGykKhWt-xEKSUBlc8kd-d8cvlNj40r0UCXt1e1xfUwbGiajCrj0dslIr3FY8gok7KZx5XwfUx84pRugvUe1h6lGm_Gic8h18iEq6YZMb7euHJn3Qe0O_GljlECo6C6Xsj1LKb_3uNloGBmqx733IU9T3Mo0gLfoDWx_gSlconfseiiycOluhvTp76gLWsVn5u5Q6zNm0g50YRM-r1_xR-AmwK1u3lB1xNlIfV',
                'json' => [
                    'id' => 's1',
                    'user_id' => 'ada',
                    'server_session_id' => 'z1',
                    'team' => 'acme',
                    'auth_time' => 1700000000,
                    'acr' => 'mfa',
                    'amr' => [
                        'pwd',
                        'mfa',
                    ],
                    'claims' => [
                        'sub' => 'ada',
                    ],
                    'tokens' => [
                        'access_token' => 'access-1',
                        'expires_at' => 1700003600,
                        'refresh_token' => 'refresh-1',
                        'id_token' => 'id-1',
                    ],
                    'resources' => [
                        'https://api.example.com' => [
                            'access_token' => 'access-1',
                            'expires_at' => 1700003600,
                            'refresh_token' => 'refresh-1',
                            'id_token' => 'id-1',
                        ],
                    ],
                    'created_at' => 1700000000,
                    'last_used' => 1700000000,
                ],
            ],
            [
                'name' => 'login attempts',
                'purpose' => 'attempt',
                'now' => 1700000000,
                'sealed' => 'ATP4Vf3MobtzuxuSgz8KgEaUItiCIr8heDT2QtC-oSMqt1P_jFy5H_CQ3MPkUqcSq3AeGwYW_ZsDIUOrcpHwq6FFw4EaiDN2Xlu6kMFKU8wdaHti32TWxKfZce96n9_tH4rUrhwSOJS0Nfkl8ABODUzfeuBbUtEcQ6I7Un9qiS0ReiAPd6Gfq_W_nJr2K_XGMwu0sxDUPI0x-6-bOTpkIuQLYTQD1I-vQyrlP0iCyrDrW_VY7oRdU2XblKhIpp40seWWUauJcC5rihyl4hPr_dlB-8DYJzhbuxGWP1MPrFr1q49JUYu_lFtMgej9mVyi0RoN6ZtEM3iojsZX',
                'json' => [
                    [
                        'state' => 'state-1',
                        'nonce' => 'nonce-1',
                        'verifier' => 'verifier-1',
                        'return_to' => '/home',
                        'scopes' => [
                            'openid',
                            'offline_access',
                        ],
                        'created_at' => 1700000000,
                        'team' => 'acme',
                        'assurance' => [
                            'mfa' => true,
                            'maxAgeSeconds' => 300,
                            'acrValues' => [
                                'mfa',
                            ],
                        ],
                    ],
                ],
            ],
        ],
    ];

    private const array COOKIE_NAMES = [
        [
            'project' => 'abc',
            'secure' => true,
            'name' => '__Host-zitadel_session_abc',
            'shared' => '__Host-zitadel_session',
        ],
        [
            'project' => 'abc',
            'secure' => false,
            'name' => 'zitadel_session_abc',
            'shared' => 'zitadel_session',
        ],
        [
            'project' => 'a b;c',
            'secure' => true,
            'name' => '__Host-zitadel_session_a%20b%3Bc',
            'shared' => '__Host-zitadel_session',
        ],
    ];

    private const array PROBE = [
        [
            'name' => 'live',
            'status' => 200,
            'body' => [
                'session_id' => 's',
                'project_id' => 'abc',
                'user_id' => 'ada',
                'user' => [
                    'identifier' => 'ada@example.com',
                    'identifier_property' => 'email',
                    'display' => 'Ada',
                ],
            ],
            'verdict' => 'live',
        ],
        [
            'name' => 'unauthorized',
            'status' => 401,
            'body' => [
                'code' => 'auth.unauthorized',
            ],
            'verdict' => 'refused',
        ],
        [
            'name' => 'session not found',
            'status' => 404,
            'body' => [
                'code' => 'sess.not_found',
            ],
            'verdict' => 'refused',
        ],
        [
            'name' => 'route not found',
            'status' => 404,
            'body' => [
                'code' => 'req.not_found',
            ],
            'verdict' => 'undecided',
        ],
        [
            'name' => 'bare not found',
            'status' => 404,
            'body' => [],
            'verdict' => 'undecided',
        ],
        [
            'name' => 'another project',
            'status' => 403,
            'body' => [
                'code' => 'sess.project_mismatch',
            ],
            'verdict' => 'anonymous',
        ],
        [
            'name' => 'forbidden',
            'status' => 403,
            'body' => [
                'code' => 'auth.forbidden',
            ],
            'verdict' => 'undecided',
        ],
        [
            'name' => 'answer of another project',
            'status' => 200,
            'body' => [
                'session_id' => 's',
                'project_id' => 'abcd',
                'user_id' => 'ada',
            ],
            'verdict' => 'anonymous',
        ],
        [
            'name' => 'no user',
            'status' => 200,
            'body' => [
                'session_id' => 's',
                'project_id' => 'abc',
            ],
            'verdict' => 'anonymous',
        ],
        [
            'name' => 'not JSON',
            'status' => 200,
            'body' => '<html>',
            'verdict' => 'undecided',
        ],
        [
            'name' => 'server error',
            'status' => 500,
            'body' => [],
            'verdict' => 'undecided',
        ],
        [
            'name' => 'rate limit',
            'status' => 429,
            'body' => [],
            'verdict' => 'undecided',
        ],
    ];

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
        yield 'has no prefix over http' => [static function (self $t): void {
            $source = new ZitadelCookieSession($t->sealer(), $t->lifetime(), $t->clock, false);
            $cookies = $source->save($t->session());
            self::assertSame('zitadel-session', $cookies[0]->name);
            self::assertStringNotContainsString('Secure', $cookies[0]->toHeader());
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
        yield 'clears the unused chunks of a smaller session' => [static function (self $t): void {
            $source = $t->cookieSource();
            $source->save($t->session(claims: ['x' => str_repeat('a', 9000)]));
            $cleared = array_filter($source->save($t->session()->withStored(3)), static fn(ZitadelCookie $c): bool => $c->maxAge === 0);
            self::assertCount(3, $cleared);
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
        yield 'ends after ten minutes without use' => [static function (self $t): void {
            $cookies = $t->cookieSource()->save($t->session());
            $later = new ZitadelFixedClock($t->clock->now()->getTimestamp() + 600);
            $ended = new ZitadelCookieSession($t->sealer(), new ZitadelLifetime(new \DateInterval('PT600S'), new \DateInterval('PT3600S')), $later);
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
        yield 'deleted at the end' => [static function (self $t): void {
            $store = new ZitadelMemoryStore();
            $source = new ZitadelStoredSession($store, $t->sealer(), $t->lifetime(), $t->clock);
            $login = $t->session();
            $source->save($login);
            $source->end($login);
            self::assertNull($store->read($login->id));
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
        $status = is_int($case['status']) ? $case['status'] : throw new \RuntimeException('status must be an int');
        $this->override = static fn(): ResponseInterface => self::json($status, $case['body']);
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
        foreach (self::PROBE as $case) {
            yield $case['name'] => [$case];
        }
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

    public function testTheAnswerIsRememberedByEveryCopy(): void
    {
        $source = $this->source();
        $copy = $source->forServer(new ZitadelIssuer(self::SERVER));
        $request = $this->browse('GET', '/', [self::SHARED => 'other']);

        foreach ([$source, $copy, $source] as $one) {
            self::assertNull($one->load($request));
        }
        self::assertCount(1, $this->server()->requests);
    }

    public function testASharedSessionIsCopiedToTheCookieOfTheApplication(): void
    {
        $this->override = fn(): ResponseInterface => self::json(200, [...$this->live(), 'expires_at' => gmdate('c', $this->clock->now()->getTimestamp() + 60)]);
        [, $cookies] = $this->source()->probe($this->browse('GET', '/', [self::SHARED => 'live']));

        self::assertSame([self::OWN . '=live; Path=/; Max-Age=60; HttpOnly; Secure; SameSite=Lax'], array_map(static fn(ZitadelCookie $c): string => $c->toHeader(), $cookies));
    }

    public function testASharedSessionWithoutAnEndIsACookieOfTheBrowserSession(): void
    {
        [, $cookies] = $this->source()->probe($this->browse('GET', '/', [self::SHARED => 'live']));

        self::assertSame([self::OWN . '=live; Path=/; HttpOnly; SameSite=Lax; Secure'], array_map(static fn(ZitadelCookie $c): string => $c->toHeader(), $cookies));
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
        $project = is_string($case['project']) ? $case['project'] : throw new \RuntimeException('project must be a string');
        $source = new ZitadelHostedSession(new ZitadelProjectId($project), new ZitadelSecret('s'), $this->transportHttp(), $this->clock)
            ->forServer($this->issuer->issuer, $case['secure'] === true);

        self::assertSame([$case['name'], $case['shared']], $source->cookieNames($this->browse()));
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function cookieNameCases(): iterable
    {
        foreach (self::COOKIE_NAMES as $case) {
            yield $case['name'] => [$case];
        }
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
        self::assertSame(self::OWN, $source->cookieNames($this->browse('GET', 'http://127.0.0.2/'))[0]);
    }

    public function testSignOutEndsTheSessionWithItsCsrfToken(): void
    {
        $cookies = $this->source()->signOut($this->browse('POST', '/', [self::OWN => 'live']));

        self::assertSame(0, $cookies[0]->maxAge ?? null);
        self::assertSame(self::ME . '/csrf', $this->sent(0)->getUri()->getPath());
        self::assertSame('DELETE', $this->sent()->getMethod());
        self::assertSame('csrf', $this->sent()->getHeaderLine('X-Zitadel-CSRF'));
    }

    public function testEndOfALoadedHostedSessionEndsItAtZitadel(): void
    {
        $source = $this->source();
        $session = $source->load($this->browse('GET', '/', [self::OWN => 'live']));
        self::assertNotNull($session);

        $cookies = $source->end($session);

        self::assertSame(self::OWN, $cookies[0]->name);
        self::assertSame(0, $cookies[0]->maxAge);
        self::assertSame('DELETE', $this->sent()->getMethod());
        self::assertSame([], $source->save($session));
    }

    public function testSignOutRetiresTheSharedSessionOfTheProject(): void
    {
        $names = static fn(array $cookies): array => array_column($cookies, 'name');
        $source = $this->source();

        self::assertSame([self::OWN, self::SHARED], $names($source->signOut($this->browse('POST', '/', [self::OWN => 'live', self::SHARED => 'live']))));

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
        $now = is_int($payload['now']) ? $payload['now'] : throw new \RuntimeException('now must be an int');
        $sealed = is_string($payload['sealed']) ? $payload['sealed'] : throw new \RuntimeException('sealed must be a string');
        $source = new ZitadelCookieSession($this->vectorSealer(self::COOKIE['secret']), $this->lifetime(), new ZitadelFixedClock($now));
        $session = $source->load($this->request([new ZitadelCookie(self::NAME, $sealed, 60)]));

        self::assertNotNull($session);
        self::assertSame('ada', $session->userId->value);
        self::assertSame('acme', $session->team?->value);
        self::assertSame('access-1', $session->tokens->accessToken->reveal());
        self::assertSame('refresh-1', ($session->resources['https://api.example.com'] ?? null)?->refreshToken?->reveal());
    }

    /** @return iterable<string, array{mixed}> */
    public static function cookiePayloads(): iterable
    {
        foreach (self::COOKIE['payloads'] as $payload) {
            if ($payload['name'] === 'session') {
                yield 'the session: ' . $payload['name'] => [$payload];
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
        foreach (self::COOKIE['payloads'] as $payload) {
            yield 'the clear form: ' . $payload['name'] => [static function (self $t) use ($payload): void {
                $plain = $t->vectorSealer(self::COOKIE['secret'])->open($payload['purpose'], $payload['sealed']);
                self::assertEquals($payload['json'], json_decode($plain, true));
            }];
        }
        yield 'a large session is split' => [static function (self $t): void {
            $chunk = self::COOKIE['chunkSize'];
            $cookies = $t->cookieSource()->save($t->session(claims: ['large' => str_repeat('x', 2 * $chunk)]));
            self::assertGreaterThanOrEqual(3, count($cookies));
            self::assertSame($chunk, strlen($cookies[0]->value));
            self::assertSame(self::NAME . '.1', $cookies[0]->name);
        }];
        yield 'too many chunks' => [static function (self $t): void {
            $t->expectException(ZitadelSessionTooLargeException::class);
            $t->cookieSource()->save($t->session(claims: ['large' => str_repeat('x', self::COOKIE['chunkSize'] * self::COOKIE['maxChunks'])]));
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
            $sealer = $t->vectorSealer(self::RESOURCES['secret']);
            $payload = self::RESOURCES['payloads'][0];
            $source = new ZitadelCookieSession($sealer, $t->lifetime(), new ZitadelFixedClock($payload['now']));
            $session = $source->load($t->request([new ZitadelCookie(self::NAME, $payload['sealed'], 60)]));
            self::assertNotNull($session);
            self::assertCount(3, $session->resources);
            self::assertArrayHasKey('https://calendar.example.com', $session->resources);
            self::assertNull($session->resources['https://calendar.example.com']);
        }];
        yield 'keeps the project of a resource' => [static function (self $t): void {
            $sealer = $t->vectorSealer(self::RESOURCES['secret']);
            $payload = self::RESOURCES['payloads'][0];
            $source = new ZitadelCookieSession($sealer, $t->lifetime(), new ZitadelFixedClock($payload['now']));
            $session = $source->load($t->request([new ZitadelCookie(self::NAME, $payload['sealed'], 60)]));
            self::assertNotNull($session);
            self::assertSame('287456', ($session->resourceProjects['https://payroll.example.com'] ?? null)?->value);
        }];
        yield 'saves them as they were' => [static function (self $t): void {
            $sealer = $t->vectorSealer(self::RESOURCES['secret']);
            $payload = self::RESOURCES['payloads'][0];
            $source = new ZitadelCookieSession($sealer, $t->lifetime(), new ZitadelFixedClock($payload['now']));
            $session = $source->load($t->request([new ZitadelCookie(self::NAME, $payload['sealed'], 60)]));
            self::assertNotNull($session);
            $saved = $source->save($session);
            $plain = json_decode($sealer->open($payload['name'], $saved[0]->value), true);
            self::assertIsArray($plain);
            self::assertEquals($payload['json']['resources'], $plain['resources']);
        }];
    }

    private function vectorSealer(string $secret): ZitadelSealer
    {
        return new ZitadelSealer([new ZitadelSecret($secret)]);
    }
}
