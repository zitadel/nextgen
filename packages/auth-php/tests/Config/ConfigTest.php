<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Config;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\Attributes\TestWith;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Config\ZitadelLifetime;
use Zitadel\Auth\Config\ZitadelSignInOptions;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelProjectId;
use Zitadel\Auth\ZitadelAuthOptions;

final class ConfigTest extends TestCase
{
    private const array SIGN_IN_OPTIONS = [
        'valid' => [
            [],
            [
                'accountName' => 'ada@example.com',
                'flowPurpose' => 'reauth',
                'teamId' => 'acme',
            ],
            [
                'flowPurpose' => 'link_account',
            ],
        ],
        'invalid' => [
            [
                'flowPurpose' => 'other',
            ],
            [
                'accountName' => 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
            ],
            [
                'accountName' => "a\x00b",
            ],
            [
                'accountName' => "a\u{202E}b",
            ],
            [
                'teamId' => 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
            ],
            [
                'teamId' => "a\nb",
            ],
        ],
    ];

    private const array LOGIN_PATHS = [
        'valid' => [
            '/login',
            '/auth/sign-in',
            '/login/',
            '/login?lang=de',
            '/a.b/login',
        ],
        'invalid' => [
            '',
            'login',
            '//evil.example',
            'https://evil.example/login',
            '/\\evil.example',
            '/a//b',
            '/../admin',
            '/a/%2e%2e/b',
            '/./login',
            "/\tlogin",
            "/log\nin",
        ],
    ];

    private const array BASE = ['ZITADEL_ISSUER' => 'https://z.example.com', 'ZITADEL_CLIENT_ID' => 'app'];

    private const array WEB = [
        'ZITADEL_REDIRECT_URL' => 'https://app.example.com/auth/callback',
        'ZITADEL_SECRET' => 'new, old',
        'ZITADEL_SESSION_IDLE' => '60',
        'ZITADEL_SESSION_MAX' => '120',
    ];

    #[TestWith(['issuer', 'https://z.example.com'])]
    #[TestWith(['client id', 'app'])]
    #[TestWith(['no client secret', null])]
    #[TestWith(['redirect url', 'https://app.example.com/auth/callback'])]
    #[TestWith(['secrets', ['new', 'old']])]
    #[TestWith(['idle time', 60])]
    #[TestWith(['maximum time', 120])]
    #[TestWith(['a client secret alone', 's'])]
    #[TestWith(['no redirect url without web login', null])]
    #[TestWith(['no lifetime without web login', null])]
    public function testFromEnv(string $claim, mixed $want): void
    {
        $web = ZitadelAuthConfig::fromEnv([...self::BASE, ...self::WEB]);
        $secret = ZitadelAuthConfig::fromEnv([...self::BASE, 'ZITADEL_CLIENT_SECRET' => 's']);

        self::assertSame($want, match ($claim) {
            'issuer' => $web->issuer->value,
            'client id' => $web->clientId?->value,
            'no client secret' => $web->clientSecret,
            'redirect url' => $web->redirectUrl?->toString(),
            'secrets' => array_map(static fn(ZitadelSecret $s): string => $s->reveal(), $web->secrets),
            'idle time' => $web->lifetime?->idle->s,
            'maximum time' => $web->lifetime?->max->s,
            'a client secret alone' => $secret->clientSecret?->reveal(),
            'no redirect url without web login' => $secret->redirectUrl,
            'no lifetime without web login' => $secret->lifetime,
            default => self::fail('No such claim: ' . $claim),
        });
    }

    #[TestWith(['ZITADEL_ISSUER', ''], 'no issuer')]
    #[TestWith(['ZITADEL_CLIENT_ID', ''], 'no client id')]
    #[TestWith(['ZITADEL_CLIENT_SECRET', ''], 'an empty client secret')]
    #[TestWith(['ZITADEL_SESSION_IDLE', 'x'], 'an idle time that is no number')]
    #[TestWith(['ZITADEL_SESSION_IDLE', '1.5'], 'a fraction')]
    #[TestWith(['ZITADEL_SESSION_MAX', '0'], 'a zero maximum')]
    #[TestWith(['ZITADEL_SECRET', 'a,,b'], 'an empty secret in the list')]
    public function testFromEnvNamesTheVariable(string $name, string $value): void
    {
        self::assertField($name, static fn(): ZitadelAuthConfig => ZitadelAuthConfig::fromEnv([...self::BASE, ...self::WEB, $name => $value]));
    }

    /** @param array<string, string> $web */
    #[TestWith([[]], 'without web login')]
    #[TestWith([self::WEB], 'with web login')]
    public function testFromEnvKeepsTheOptions(array $web): void
    {
        $signIn = new ZitadelSignInOptions(teamId: 'acme');
        $timeout = new \DateInterval('PT9S');

        $config = ZitadelAuthConfig::fromEnv([...self::BASE, ...$web], loginPath: '/enter', signIn: $signIn, trustForwardedHeaders: true, proxyTimeout: $timeout);

        self::assertSame(
            ['/enter', $signIn, true, $timeout],
            [$config->loginPath, $config->signIn, $config->trustForwardedHeaders, $config->proxyTimeout],
        );
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('defaults')]
    public function testWithDefaults(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function defaults(): iterable
    {
        yield 'leeway' => [static function (self $t): void {
            self::assertSame(60, (new ZitadelAuthConfig('https://id.example.com', new ZitadelClientId('app')))->leewaySeconds());
        }];
        yield 'return address' => [static function (self $t): void {
            self::assertSame('/', (new ZitadelAuthConfig('https://id.example.com', new ZitadelClientId('app')))->defaultReturnTo);
        }];
        yield 'no scopes' => [static function (self $t): void {
            self::assertSame([], (new ZitadelAuthConfig('https://id.example.com', new ZitadelClientId('app')))->scopes);
        }];
        yield 'no redirect url' => [static function (self $t): void {
            self::assertNull((new ZitadelAuthConfig('https://id.example.com', new ZitadelClientId('app')))->redirectUrl);
        }];
        yield 'mfa' => [static function (self $t): void {
            self::assertSame(['mfa'], new ZitadelAuthOptions()->mfaAcrValues);
        }];
        yield 'a zero leeway' => [static function (self $t): void {
            self::assertSame(0, new ZitadelAuthConfig('https://id.example.com', new ZitadelClientId('app'), leeway: new \DateInterval('PT0S'))->leewaySeconds());
        }];
        yield 'a plain issuer' => [static function (self $t): void {
            self::assertField('issuer', static fn(): ZitadelAuthConfig => new ZitadelAuthConfig('http://id.example.com', new ZitadelClientId('app')));
        }];
        yield 'an empty client id' => [static function (self $t): void {
            self::assertField('clientId', static fn(): ZitadelAuthConfig => new ZitadelAuthConfig('https://id.example.com', new ZitadelClientId('')));
        }];
        yield 'a web login without a client' => [static function (self $t): void {
            self::assertField('clientId', static fn(): ZitadelAuthConfig => new ZitadelAuthConfig('https://id.example.com', redirectUrl: 'https://app.example.com/callback'));
        }];
        yield 'a client secret without a client' => [static function (self $t): void {
            self::assertField('clientSecret', static fn(): ZitadelAuthConfig => new ZitadelAuthConfig('https://id.example.com', clientSecret: new ZitadelSecret('secret')));
        }];
        yield 'an API without a client' => [static function (self $t): void {
            self::assertNull(new ZitadelAuthConfig('https://id.example.com')->clientId);
        }];
        yield 'an environment of an API without a client' => [static function (self $t): void {
            self::assertNull(ZitadelAuthConfig::fromEnv(['ZITADEL_ISSUER' => 'https://id.example.com'])->clientId);
        }];
        yield 'a negative leeway' => [static function (self $t): void {
            $negative = new \DateInterval('PT1S');
            $negative->invert = 1;
            self::assertField('leeway', static fn(): ZitadelAuthConfig => new ZitadelAuthConfig('https://id.example.com', new ZitadelClientId('app'), leeway: $negative));
        }];
        yield 'a leeway of 5 minutes' => [static function (self $t): void {
            self::assertSame(300, new ZitadelAuthConfig('https://id.example.com', new ZitadelClientId('app'), leeway: new \DateInterval('PT300S'))->leewaySeconds());
        }];
        yield 'a leeway over 5 minutes' => [static function (self $t): void {
            self::assertField('leeway', static fn(): ZitadelAuthConfig => new ZitadelAuthConfig('https://id.example.com', new ZitadelClientId('app'), leeway: new \DateInterval('PT301S')));
        }];
        yield 'a return address of another site' => [static function (self $t): void {
            self::assertField('defaultReturnTo', static fn(): ZitadelAuthConfig => new ZitadelAuthConfig('https://id.example.com', new ZitadelClientId('app'), defaultReturnTo: 'https://evil.example'));
        }];
        yield 'a protocol relative return address' => [static function (self $t): void {
            self::assertField('defaultReturnTo', static fn(): ZitadelAuthConfig => new ZitadelAuthConfig('https://id.example.com', new ZitadelClientId('app'), defaultReturnTo: '//evil.example'));
        }];
        yield 'a backslash return address' => [static function (self $t): void {
            self::assertField('defaultReturnTo', static fn(): ZitadelAuthConfig => new ZitadelAuthConfig('https://id.example.com', new ZitadelClientId('app'), defaultReturnTo: '/\\evil.example'));
        }];
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('webLogin')]
    public function testValidateWebLogin(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function webLogin(): iterable
    {
        yield 'without ZITADEL_REDIRECT_URL' => [static function (self $t): void {
            $env = [...self::BASE, ...self::WEB];
            unset($env['ZITADEL_REDIRECT_URL']);
            self::assertField('ZITADEL_REDIRECT_URL', static fn(): ZitadelAuthConfig => ZitadelAuthConfig::fromEnv($env));
        }];
        yield 'without ZITADEL_SECRET' => [static function (self $t): void {
            $env = [...self::BASE, ...self::WEB];
            unset($env['ZITADEL_SECRET']);
            self::assertField('ZITADEL_SECRET', static fn(): ZitadelAuthConfig => ZitadelAuthConfig::fromEnv($env));
        }];
        yield 'without ZITADEL_SESSION_IDLE' => [static function (self $t): void {
            $env = [...self::BASE, ...self::WEB];
            unset($env['ZITADEL_SESSION_IDLE']);
            self::assertField('ZITADEL_SESSION_IDLE', static fn(): ZitadelAuthConfig => ZitadelAuthConfig::fromEnv($env));
        }];
        yield 'without ZITADEL_SESSION_MAX' => [static function (self $t): void {
            $env = [...self::BASE, ...self::WEB];
            unset($env['ZITADEL_SESSION_MAX']);
            self::assertField('ZITADEL_SESSION_MAX', static fn(): ZitadelAuthConfig => ZitadelAuthConfig::fromEnv($env));
        }];
        yield 'no secrets' => [static function (self $t): void {
            self::assertField('secrets', static fn(): ZitadelAuthConfig => new ZitadelAuthConfig('https://z.example.com', new ZitadelClientId('app'), redirectUrl: 'https://a.example.com', secrets: []));
        }];
        yield 'no lifetime' => [static function (self $t): void {
            self::assertField('lifetime', static fn(): ZitadelAuthConfig => new ZitadelAuthConfig('https://z.example.com', new ZitadelClientId('app'), redirectUrl: 'https://a.example.com', secrets: [new ZitadelSecret(str_repeat('a', 32))]));
        }];
        yield 'secrets without a redirect url' => [static function (self $t): void {
            self::assertField('redirectUrl', static fn(): ZitadelAuthConfig => new ZitadelAuthConfig('https://z.example.com', new ZitadelClientId('app'), secrets: [new ZitadelSecret(str_repeat('a', 32))]));
        }];
        yield 'a lifetime without a redirect url' => [static function (self $t): void {
            $lifetime = new ZitadelLifetime(new \DateInterval('PT1H'), new \DateInterval('P1D'));
            self::assertField('redirectUrl', static fn(): ZitadelAuthConfig => new ZitadelAuthConfig('https://z.example.com', new ZitadelClientId('app'), lifetime: $lifetime));
        }];
        yield 'a plain redirect url' => [static function (self $t): void {
            self::assertField('redirectUrl', static fn(): ZitadelAuthConfig => new ZitadelAuthConfig('https://z.example.com', new ZitadelClientId('app'), redirectUrl: 'http://app.example.com', secrets: [new ZitadelSecret(str_repeat('a', 32))]));
        }];
        yield 'a redirect url with a fragment' => [static function (self $t): void {
            self::assertField('redirectUrl', static fn(): ZitadelAuthConfig => new ZitadelAuthConfig('https://z.example.com', new ZitadelClientId('app'), redirectUrl: 'https://app.example.com/cb#part', secrets: [new ZitadelSecret(str_repeat('a', 32))]));
        }];
        yield 'a redirect url ending in a hash' => [static function (self $t): void {
            self::assertField('redirectUrl', static fn(): ZitadelAuthConfig => new ZitadelAuthConfig('https://z.example.com', new ZitadelClientId('app'), redirectUrl: 'https://app.example.com/cb#', secrets: [new ZitadelSecret(str_repeat('a', 32))]));
        }];
        yield 'a plain redirect url on loopback' => [static function (self $t): void {
            $loopback = ZitadelAuthConfig::fromEnv([...self::BASE, ...self::WEB, 'ZITADEL_REDIRECT_URL' => 'http://localhost:3000/cb']);
            self::assertSame('http://localhost:3000/cb', $loopback->redirectUrl?->toString());
        }];
        yield 'a lifetime' => [static function (self $t): void {
            $kept = new ZitadelLifetime(new \DateInterval('PT1H'), new \DateInterval('P1D'));
            self::assertSame([1, 1], [$kept->idle->h, $kept->max->d]);
        }];
        yield 'a zero idle time' => [static function (self $t): void {
            self::assertField('lifetime.idle', static fn(): ZitadelLifetime => new ZitadelLifetime(new \DateInterval('PT0S'), new \DateInterval('PT1H')));
        }];
        yield 'a zero maximum' => [static function (self $t): void {
            self::assertField('lifetime.max', static fn(): ZitadelLifetime => new ZitadelLifetime(new \DateInterval('PT1H'), new \DateInterval('PT0S')));
        }];
        yield 'an idle time over the maximum' => [static function (self $t): void {
            self::assertField('lifetime.idle', static fn(): ZitadelLifetime => new ZitadelLifetime(new \DateInterval('P2D'), new \DateInterval('P1D')));
        }];
    }

    private static function assertField(string $field, \Closure $build): void
    {
        try {
            $build();
            self::fail('Accepted a wrong ' . $field);
        } catch (ZitadelConfigInvalidException $error) {
            self::assertSame($field, $error->field);
        }
    }

    public function testHostedDefaults(): void
    {
        $config = new ZitadelAuthConfig('https://id.example.com', projectId: new ZitadelProjectId('abc'), projectSecret: new ZitadelSecret('s'));

        self::assertTrue($config->hosted());
        self::assertSame('/login', $config->loginPath);
        self::assertSame(5, $config->proxyTimeout->s);
        self::assertFalse($config->trustForwardedHeaders);
        self::assertNull($config->redirectUrl);
        try {
            self::fail('Accepted: ' . new ZitadelAuthConfig('https://id.example.com', projectId: new ZitadelProjectId('abc'))->loginPath);
        } catch (ZitadelConfigInvalidException $e) {
            self::assertStringContainsString('projectSecret', $e->getMessage());
        }
    }

    public function testHostedRefusesANegativeProxyTimeout(): void
    {
        $negative = new \DateInterval('PT1S');
        $negative->invert = 1;

        self::assertField('proxyTimeout', static fn(): ZitadelAuthConfig => new ZitadelAuthConfig('https://id.example.com', projectId: new ZitadelProjectId('abc'), projectSecret: new ZitadelSecret('s'), proxyTimeout: $negative));
    }

    public function testHostedSettingsFromEnv(): void
    {
        $env = ['ZITADEL_URL' => 'https://id.example.com', 'ZITADEL_PROJECT_ID' => 'abc', 'ZITADEL_PROJECT_SECRET' => 's'];
        $config = ZitadelAuthConfig::fromEnv([...$env, 'ZITADEL_REDIRECT_URL' => 'https://app.example.com/cb'], loginPath: '/sign-in');

        self::assertSame('https://id.example.com', $config->issuer->value);
        self::assertSame('abc', $config->projectId?->value);
        self::assertSame('s', $config->projectSecret?->reveal());
        self::assertSame('/sign-in', $config->loginPath);
        self::assertNull($config->redirectUrl);
        foreach (['ZITADEL_URL', 'ZITADEL_PROJECT_SECRET'] as $name) {
            try {
                self::fail('Accepted without ' . $name . ': ' . ZitadelAuthConfig::fromEnv([...$env, $name => ''])->loginPath);
            } catch (ZitadelConfigInvalidException $e) {
                self::assertStringContainsString($name, $e->getMessage());
            }
        }
    }

    public function testAClientIdKeepsTheOidcSettings(): void
    {
        $config = ZitadelAuthConfig::fromEnv([...self::BASE, 'ZITADEL_PROJECT_ID' => 'abc']);

        self::assertFalse($config->hosted());
        self::assertSame('app', $config->clientId?->value);
    }

    public function testLoginPathVectors(): void
    {
        foreach (self::LOGIN_PATHS['valid'] as $path) {
            self::assertSame($path, self::withLoginPath($path)->loginPath);
        }
        foreach (self::LOGIN_PATHS['invalid'] as $path) {
            // An empty setting means the default.
            if ($path === '') {
                self::assertNull(ZitadelAuthConfig::parseLocalPath($path));
                continue;
            }
            try {
                self::fail('Accepted: ' . self::withLoginPath($path)->loginPath);
            } catch (ZitadelConfigInvalidException) {
                self::assertNull(ZitadelAuthConfig::parseLocalPath($path));
            }
        }
    }

    public function testSignInOptionVectors(): void
    {
        $build = static function (array $case): ZitadelSignInOptions {
            $text = static fn(string $name): ?string => is_string($case[$name] ?? null) ? $case[$name] : null;

            return new ZitadelSignInOptions($text('accountName'), $text('flowPurpose'), $text('teamId'));
        };
        foreach (self::SIGN_IN_OPTIONS['valid'] as $case) {
            self::assertInstanceOf(ZitadelSignInOptions::class, $build($case));
        }
        foreach (self::SIGN_IN_OPTIONS['invalid'] as $case) {
            try {
                self::fail('Accepted: ' . var_export($build($case), true));
            } catch (ZitadelConfigInvalidException $e) {
                self::assertNotSame('', $e->getMessage());
            }
        }
    }

    private static function withLoginPath(string $path): ZitadelAuthConfig
    {
        return new ZitadelAuthConfig('https://id.example.com', projectId: new ZitadelProjectId('abc'), projectSecret: new ZitadelSecret('s'), loginPath: $path);
    }
}
