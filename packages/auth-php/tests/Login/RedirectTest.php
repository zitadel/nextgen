<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Login;

use Nyholm\Psr7\Factory\Psr17Factory;
use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\Attributes\TestWith;
use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\Config\ZitadelSignInOptions;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Login\ZitadelAttemptCookie;
use Zitadel\Auth\Login\ZitadelLogin;
use Zitadel\Auth\Login\ZitadelLoginAttempt;
use Zitadel\Auth\Login\ZitadelRedirect;
use Zitadel\Auth\Login\ZitadelReturnTo;
use Zitadel\Auth\Session\ZitadelCookie;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Tests\AuthTestCase;

final class RedirectTest extends AuthTestCase
{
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

    private const array PENDING_SIGN_IN = [
        'pending' => [
            'auth_request=1',
            'flow=abc',
            'flow=',
            'flow_purpose=profiling',
            'flow_purpose=reauth',
            'flow_purpose=link_account',
        ],
        'none' => [
            '',
            'flow_purpose=login',
            'flow_purpose=register',
            'flow_purpose=recovery',
            'next=%2Fa',
        ],
    ];

    private const array LOGIN_REDIRECTS = [
        [
            'name' => 'next holds the path and the query',
            'loginPath' => '/login',
            'request' => '/reports?tab=open',
            'options' => [],
            'path' => '/login',
            'query' => [
                'next' => '/reports?tab=open',
            ],
        ],
        [
            'name' => 'sign-in options go beside next',
            'loginPath' => '/login',
            'request' => '/a',
            'options' => [
                'accountName' => 'ada@example.com',
                'flowPurpose' => 'reauth',
                'teamId' => 'acme',
            ],
            'path' => '/login',
            'query' => [
                'next' => '/a',
                'account_name' => 'ada@example.com',
                'flow_purpose' => 'reauth',
                'team_id' => 'acme',
            ],
        ],
        [
            'name' => 'an earlier next is not nested',
            'loginPath' => '/login',
            'request' => '/a?next=%2Fb&x=1',
            'options' => [],
            'path' => '/login',
            'query' => [
                'next' => '/a?x=1',
            ],
        ],
        [
            'name' => 'the login path keeps its query but not its next',
            'loginPath' => '/login?lang=de&next=%2Fz',
            'request' => '/a',
            'options' => [],
            'path' => '/login',
            'query' => [
                'lang' => 'de',
                'next' => '/a',
            ],
        ],
    ];

    private const array RETURN_TO = [
        'origin' => 'https://app.example.com/auth/callback',
        'safe' => [
            [
                'value' => '/',
                'path' => '/',
            ],
            [
                'value' => '/orders',
                'path' => '/orders',
            ],
            [
                'value' => '/orders?page=2#top',
                'path' => '/orders',
            ],
            [
                'value' => 'https://app.example.com/orders',
                'path' => '/orders',
            ],
        ],
        'refused' => [
            '',
            'orders',
            'https://evil.example.com/',
            '//evil.com',
            '/\\evil.com',
            '\\\\evil.com',
            '/%5Cevil.com',
            "/\tevil.com",
            "/\n/evil.com",
            ' /orders',
            'https://user@app.example.com/',
            'javascript:alert(1)',
            'http://app.example.com/orders',
            '/%2F%2Fevil.com',
        ],
    ];

    #[DataProvider('returnAddresses')]
    public function testParseReturnTo(string $value, ?string $expected): void
    {
        if ($value === 'redirect') {
            $response = new ZitadelRedirect(new \Uri\Rfc3986\Uri('/x'), [new ZitadelCookie('a', 'b', 1)])->toResponse(new Psr17Factory());
            self::assertSame(302, $response->getStatusCode());
            self::assertSame('/x', $response->getHeaderLine('Location'));
            self::assertNotSame('', $response->getHeaderLine('Set-Cookie'));

            return;
        }
        self::assertSame($expected, ZitadelReturnTo::parse($value, new \Uri\Rfc3986\Uri('https://app.example.com/auth/callback')));
    }

    /** @return iterable<string, array{string, ?string}> */
    public static function returnAddresses(): iterable
    {
        yield '/orders?x=1#y' => ['/orders?x=1#y', '/orders?x=1#y'];
        yield '/a?b=1#c' => ['/a?b=1#c', '/a?b=1#c'];
        yield 'https://app.example.com/a' => ['https://app.example.com/a', '/a'];
        yield 'https://evil.example.com/a' => ['https://evil.example.com/a', null];
        yield 'http://app.example.com/a' => ['http://app.example.com/a', null];
        yield '//evil.example.com' => ['//evil.example.com', null];
        yield '/\\evil.example.com' => ['/\\evil.example.com', null];
        yield '\\\\evil.com' => ['\\\\evil.com', null];
        yield '/%5Cevil.com' => ['/%5Cevil.com', null];
        yield '/%2Fevil.com' => ['/%2Fevil.com', null];
        yield '/%2F%2Fevil' => ['/%2F%2Fevil', null];
        yield 'javascript:alert(1)' => ['javascript:alert(1)', null];
        yield '/a(newline)' => ["/a\n", null];
        yield '/(tab)evil' => ["/\tevil", null];
        yield '/(newline)/evil.com' => ["/\n/evil.com", null];
        yield ' /a' => [' /a', null];
        yield 'orders' => ['orders', null];
        yield 'empty' => ['', null];
        yield 'https://u@app.example.com/a' => ['https://u@app.example.com/a', null];
        yield 'https://app.example.com//evil' => ['https://app.example.com//evil', null];
        yield 'a dot segment before two slashes' => ['/.//evil.example.com', null];
        yield 'a parent segment before two slashes' => ['/a/..//evil.example.com', null];
        yield 'an escaped dot segment before two slashes' => ['/%2e%2e//evil.example.com', null];
        yield 'a dot segment before an encoded slash' => ['/./%2fevil.example.com', null];
        yield 'a path that is no UTF-8' => ['/%ff', null];
        yield 'the default port' => ['https://app.example.com:443/a', '/a'];
        yield 'another port' => ['https://app.example.com:8443/a', null];
        yield 'a redirect sets the cookies' => ['redirect', null];
    }


    /** @param \Closure(self): void $case */
    #[DataProvider('attemptCookieCases')]
    public function testAttemptCookie(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function attemptCookieCases(): iterable
    {
        yield 'is a secure host cookie' => [static function (self $t): void {
            $cookie = new ZitadelAttemptCookie(new ZitadelSealer([new ZitadelSecret(str_repeat('s', 32))]), $t->clock);
            $now = $t->clock->now()->getTimestamp();
            $attempts = array_map(static fn(int $i): ZitadelLoginAttempt => new ZitadelLoginAttempt("s{$i}", 'n', 'v', '/', $now), range(1, 7));
            $written = $cookie->write($attempts);

            self::assertSame('__Host-zitadel-attempt', $written->name);
            self::assertTrue($written->secure);
            self::assertStringContainsString('HttpOnly', $written->toHeader());
        }];
        yield 'keeps the newest five' => [static function (self $t): void {
            $cookie = new ZitadelAttemptCookie(new ZitadelSealer([new ZitadelSecret(str_repeat('s', 32))]), $t->clock);
            $now = $t->clock->now()->getTimestamp();
            $attempts = array_map(static fn(int $i): ZitadelLoginAttempt => new ZitadelLoginAttempt("s{$i}", 'n', 'v', '/', $now), range(1, 7));
            $written = $cookie->write($attempts);

            self::assertSame(['s3', 's4', 's5', 's6', 's7'], array_column($cookie->read($t->request([$written])), 'state'));
        }];
        yield 'drops old attempts' => [static function (self $t): void {
            $cookie = new ZitadelAttemptCookie(new ZitadelSealer([new ZitadelSecret(str_repeat('s', 32))]), $t->clock);
            $now = $t->clock->now()->getTimestamp();
            $attempts = array_map(static fn(int $i): ZitadelLoginAttempt => new ZitadelLoginAttempt("s{$i}", 'n', 'v', '/', $now), range(1, 7));
            $written = $cookie->write($attempts);
            $t->clock->advance(600);

            self::assertSame([], $cookie->read($t->request([$written])));
        }];
        yield 'is removed when empty' => [static function (self $t): void {
            $cookie = new ZitadelAttemptCookie(new ZitadelSealer([new ZitadelSecret(str_repeat('s', 32))]), $t->clock);
            $now = $t->clock->now()->getTimestamp();
            $attempts = array_map(static fn(int $i): ZitadelLoginAttempt => new ZitadelLoginAttempt("s{$i}", 'n', 'v', '/', $now), range(1, 7));
            $written = $cookie->write($attempts);

            self::assertSame(0, $cookie->write([])->maxAge);
        }];
        yield 'an attempt is read back' => [static function (self $t): void {
            $attempt = new ZitadelLoginAttempt('s', 'n', 'secret-verifier', '/r', 5, new ZitadelAssurance(mfa: true, maxAge: new \DateInterval('PT3S')));

            self::assertEquals($attempt, ZitadelLoginAttempt::fromArray($attempt->toArray()));
        }];
        yield 'a partial attempt is none' => [static function (self $t): void {
            self::assertNull(ZitadelLoginAttempt::fromArray(['state' => 's']));
        }];
        yield 'a dump hides the verifier' => [static function (self $t): void {
            $attempt = new ZitadelLoginAttempt('s', 'n', 'secret-verifier', '/r', 5, new ZitadelAssurance(mfa: true, maxAge: new \DateInterval('PT3S')));

            self::assertStringNotContainsString('secret-verifier', var_export($attempt->__debugInfo(), true));
        }];
    }

    /** @param string|null $path the path of a safe address, null for a refused one */
    #[DataProvider('returnToVectors')]
    public function testReturnToVectors(string $value, ?string $path): void
    {
        $origin = new \Uri\Rfc3986\Uri(self::RETURN_TO['origin']);
        $result = ZitadelReturnTo::parse($value, $origin);

        self::assertSame($path, $result === null ? null : parse_url($result, PHP_URL_PATH));
    }

    /** @return iterable<string, array{string, ?string}> */
    public static function returnToVectors(): iterable
    {
        foreach (self::RETURN_TO['safe'] as $index => $case) {
            yield 'safe ' . $index => [$case['value'], $case['path']];
        }
        foreach (self::RETURN_TO['refused'] as $index => $value) {
            yield 'refused ' . json_encode($value, JSON_THROW_ON_ERROR) . ' ' . $index => [$value, null];
        }
    }

    public function testAttemptVectors(): void
    {
        $attempts = $this->sealed('cookie', self::COOKIE['secret'], self::COOKIE['payloads']);

        self::assertCount(1, $attempts);
        self::assertSame('state-1', $attempts[0]->state);
        self::assertSame('verifier-1', $attempts[0]->verifier);
        self::assertTrue($attempts[0]->assurance?->mfa);
    }

    public function testResourceVectorAttempt(): void
    {
        $attempts = $this->sealed('resources', self::RESOURCES['secret'], self::RESOURCES['payloads']);

        self::assertCount(1, $attempts);
        self::assertCount(2, $attempts[0]->resources);
        $projects = $attempts[0]->toArray()['projects'] ?? null;
        self::assertSame('287456', Json::map($projects)['https://payroll.example.com'] ?? null);
    }

    /**
     * Reads the login attempts that another library sealed.
     *
     * @param list<array<string, mixed>> $payloads
     *
     * @return list<ZitadelLoginAttempt>
     */
    private function sealed(string $name, string $secret, array $payloads): array
    {
        foreach ($payloads as $case) {
            if ($case['purpose'] !== 'attempt') {
                continue;
            }
            $clock = new ZitadelFixedClock(new \DateTimeImmutable('@' . self::text($case['now'])));
            $cookie = new ZitadelAttemptCookie(new ZitadelSealer([new ZitadelSecret($secret)]), $clock);
            $request = new ServerRequest('GET', 'https://app.example.com/')->withCookieParams([$cookie->name => $case['sealed']]);
            $attempts = $cookie->read($request);

            self::assertEquals(
                json_decode(json_encode($case['json'], JSON_THROW_ON_ERROR), true),
                array_map(static fn(ZitadelLoginAttempt $a): array => $a->toArray(), $attempts),
                $name,
            );

            return $attempts;
        }
        self::fail('The file has no sealed attempt.');
    }

    /** @param array<string, mixed> $case */
    #[DataProvider('loginRedirects')]
    public function testLoginPageVectors(array $case): void
    {
        $options = Json::map($case['options']) ?? [];
        $text = static fn(string $name): ?string => is_string($options[$name] ?? null) ? $options[$name] : null;
        $url = ZitadelLogin::loginPageUrl(
            self::text($case['loginPath']),
            self::text($case['request']),
            new ZitadelSignInOptions($text('accountName'), $text('flowPurpose'), $text('teamId')),
        );
        parse_str($url->getRawQuery() ?? '', $query);
        $want = Json::map($case['query']) ?? [];
        ksort($query);
        ksort($want);

        self::assertSame($case['path'], $url->getRawPath());
        self::assertSame($want, $query);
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

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function loginRedirects(): iterable
    {
        foreach (self::LOGIN_REDIRECTS as $case) {
            yield $case['name'] => [$case];
        }
    }

    public function testTheLoginPageQueryIsSortedByName(): void
    {
        $url = ZitadelLogin::loginPageUrl('/login?z=1&lang=a+b', '/a', new ZitadelSignInOptions('ada', 'reauth', 'acme'));

        self::assertSame('account_name=ada&flow_purpose=reauth&lang=a+b&next=%2Fa&team_id=acme&z=1', $url->getRawQuery());
    }

    public function testTheAssuranceIsWrittenInTheSharedForm(): void
    {
        $sealer = new ZitadelSealer([new ZitadelSecret(str_repeat('s', 32))]);
        $cookie = new ZitadelAttemptCookie($sealer, $this->clock);
        $now = $this->clock->now()->getTimestamp();

        $written = $cookie->write([new ZitadelLoginAttempt('s', 'n', 'v', '/', $now, new ZitadelAssurance(true, new \DateInterval('PT2S'), ['x']))]);

        self::assertSame(
            [['state' => 's', 'nonce' => 'n', 'verifier' => 'v', 'return_to' => '/', 'created_at' => $now, 'assurance' => ['mfa' => true, 'maxAgeSeconds' => 2, 'acrValues' => ['x']]]],
            json_decode($sealer->open('attempt', $written->value), true),
        );
    }

    /**
     * @param array<string, mixed> $wire
     * @param array<string, mixed>|null $expected
     */
    #[TestWith([[], null], 'an empty assurance is none')]
    #[TestWith([['mfa' => true, 'maxAgeSeconds' => 3, 'acrValues' => ['x']], ['mfa' => true, 'maxAgeSeconds' => 3, 'acrValues' => ['x']]], 'the shared form is read')]
    public function testTheAssuranceOfAnAttemptIsReadInTheSharedForm(array $wire, ?array $expected): void
    {
        $sealer = new ZitadelSealer([new ZitadelSecret(str_repeat('s', 32))]);
        $cookie = new ZitadelAttemptCookie($sealer, $this->clock);
        $now = $this->clock->now()->getTimestamp();
        $value = $sealer->seal('attempt', json_encode([['state' => 's', 'nonce' => 'n', 'verifier' => 'v', 'return_to' => '/', 'created_at' => $now, 'assurance' => $wire]], JSON_THROW_ON_ERROR));
        $request = new ServerRequest('GET', 'https://app.example.com/')->withCookieParams([$cookie->name => $value]);

        self::assertSame($expected, $cookie->read($request)[0]->toArray()['assurance'] ?? null);
    }

    public function testTheLoginPageNamesNoOtherHostInNext(): void
    {
        $url = ZitadelLogin::loginPageUrl('/login', '//evil.example');

        self::assertSame('/login', $url->getRawPath());
        self::assertSame('next=%2Fevil.example', $url->getRawQuery());
    }

    public function testPendingSignInVectors(): void
    {
        foreach (self::PENDING_SIGN_IN['pending'] as $query) {
            self::assertTrue(ZitadelLogin::pendingSignIn($query), $query);
        }
        foreach (self::PENDING_SIGN_IN['none'] as $query) {
            self::assertFalse(ZitadelLogin::pendingSignIn($query), $query);
        }
    }
}
