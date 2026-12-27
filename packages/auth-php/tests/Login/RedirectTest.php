<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Login;

use Nyholm\Psr7\Factory\Psr17Factory;
use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\Attributes\DataProvider;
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
use Zitadel\Auth\Tests\Vectors;

final class RedirectTest extends AuthTestCase
{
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
        $origin = new \Uri\Rfc3986\Uri(Vectors::text(Vectors::file('return_to')['origin']));
        $result = ZitadelReturnTo::parse($value, $origin);

        self::assertSame($path, $result === null ? null : parse_url($result, PHP_URL_PATH));
    }

    /** @return iterable<string, array{string, ?string}> */
    public static function returnToVectors(): iterable
    {
        foreach (Vectors::cases('return_to', 'safe') as $name => [$case]) {
            yield 'safe ' . $name => [Vectors::text($case['value']), Vectors::text($case['path'])];
        }
        foreach (Json::strings(Vectors::file('return_to')['refused']) as $value) {
            yield 'refused ' . json_encode($value, JSON_THROW_ON_ERROR) => [$value, null];
        }
    }

    public function testAttemptVectors(): void
    {
        $attempts = $this->sealed('cookie');

        self::assertCount(1, $attempts);
        self::assertSame('state-1', $attempts[0]->state);
        self::assertSame('verifier-1', $attempts[0]->verifier);
        self::assertTrue($attempts[0]->assurance?->mfa);
    }

    public function testResourceVectorAttempt(): void
    {
        $attempts = $this->sealed('resources');

        self::assertCount(1, $attempts);
        self::assertCount(2, $attempts[0]->resources);
        $projects = $attempts[0]->toArray()['projects'] ?? null;
        self::assertSame('287456', Json::map($projects)['https://payroll.example.com'] ?? null);
    }

    /**
     * Reads the login attempts that another library sealed.
     *
     * @return list<ZitadelLoginAttempt>
     */
    private function sealed(string $name): array
    {
        $secret = new ZitadelSecret(Vectors::text(Vectors::file($name)['secret']));
        foreach (Vectors::cases($name, 'payloads') as [$case]) {
            if ($case['purpose'] !== 'attempt') {
                continue;
            }
            $clock = new ZitadelFixedClock(new \DateTimeImmutable('@' . Vectors::number($case['now'])));
            $cookie = new ZitadelAttemptCookie(new ZitadelSealer([$secret]), $clock);
            $request = new ServerRequest('GET', 'https://app.example.com/')->withCookieParams([$cookie->name => Vectors::text($case['sealed'])]);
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
        $text = static fn(string $name): ?string => isset($options[$name]) ? Vectors::text($options[$name]) : null;
        $url = ZitadelLogin::loginPageUrl(
            Vectors::text($case['loginPath']),
            Vectors::text($case['request']),
            new ZitadelSignInOptions($text('accountName'), $text('flowPurpose'), $text('teamId')),
        );
        parse_str($url->getRawQuery() ?? '', $query);
        $want = Json::map($case['query']) ?? [];
        ksort($query);
        ksort($want);

        self::assertSame($case['path'], $url->getRawPath());
        self::assertSame($want, $query);
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function loginRedirects(): iterable
    {
        yield from Vectors::cases('hosted', 'loginRedirects');
    }

    public function testPendingSignInVectors(): void
    {
        $queries = Json::map(Vectors::file('hosted')['pendingSignIn']) ?? [];
        foreach (Json::strings($queries['pending'] ?? null) as $query) {
            self::assertTrue(ZitadelLogin::pendingSignIn($query), $query);
        }
        foreach (Json::strings($queries['none'] ?? null) as $query) {
            self::assertFalse(ZitadelLogin::pendingSignIn($query), $query);
        }
    }
}
