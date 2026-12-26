<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Config;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Identifier\ZitadelClientId;

final class ZitadelAuthConfigTest extends TestCase
{
    private const array BASE = ['ZITADEL_ISSUER' => 'https://z.example.com', 'ZITADEL_CLIENT_ID' => 'app'];

    private const array WEB = [
        'ZITADEL_REDIRECT_URL' => 'https://app.example.com/auth/callback',
        'ZITADEL_SECRET' => 'new, old',
        'ZITADEL_SESSION_IDLE' => '60',
        'ZITADEL_SESSION_MAX' => '3600',
    ];

    public function testReadsAnApplicationWithoutWebLogin(): void
    {
        $config = ZitadelAuthConfig::fromEnv(self::BASE);

        self::assertSame('https://z.example.com', $config->issuer->value);
        self::assertSame('app', $config->clientId->value);
        self::assertNull($config->clientSecret);
        self::assertNull($config->redirectUrl);
        self::assertNull($config->lifetime);
    }

    public function testReadsWebLogin(): void
    {
        $config = ZitadelAuthConfig::fromEnv([...self::BASE, ...self::WEB, 'ZITADEL_CLIENT_SECRET' => 's']);

        self::assertSame('s', $config->clientSecret?->reveal());
        self::assertSame('https://app.example.com/auth/callback', $config->redirectUrl?->toString());
        self::assertSame(['new', 'old'], array_map(static fn($secret) => $secret->reveal(), $config->secrets));
        self::assertSame(60, $config->lifetime?->idle->s);
        self::assertSame(3600, $config->lifetime->max->s);
    }

    /** @param array<string, string> $env */
    #[DataProvider('refused')]
    public function testNamesTheWrongVariable(array $env, string $field): void
    {
        try {
            ZitadelAuthConfig::fromEnv($env);
            self::fail('Expected a refusal.');
        } catch (ZitadelConfigInvalidException $error) {
            self::assertSame($field, $error->field);
        }
    }

    /** @return iterable<string, array{array<string, string>, string}> */
    public static function refused(): iterable
    {
        $all = [...self::BASE, ...self::WEB];
        foreach (array_keys($all) as $name) {
            $without = $all;
            unset($without[$name]);
            yield 'without ' . $name => [$without, $name];
        }
        yield 'empty client secret' => [[...self::BASE, 'ZITADEL_CLIENT_SECRET' => ''], 'ZITADEL_CLIENT_SECRET'];
        yield 'empty secret in the list' => [[...$all, 'ZITADEL_SECRET' => 'a,,b'], 'ZITADEL_SECRET'];
        yield 'fraction' => [[...$all, 'ZITADEL_SESSION_IDLE' => '1.5'], 'ZITADEL_SESSION_IDLE'];
        yield 'zero' => [[...$all, 'ZITADEL_SESSION_MAX' => '0'], 'ZITADEL_SESSION_MAX'];
        yield 'plain http redirect' => [[...$all, 'ZITADEL_REDIRECT_URL' => 'http://app.example.com'], 'redirectUrl'];
    }

    public function testAcceptsAPlainHttpRedirectOnLoopback(): void
    {
        $config = ZitadelAuthConfig::fromEnv(
            [...self::BASE, ...self::WEB, 'ZITADEL_REDIRECT_URL' => 'http://localhost:3000/cb'],
        );

        self::assertSame('http://localhost:3000/cb', $config->redirectUrl?->toString());
    }

    public function testRefusesARedirectWithoutSecretsOrLifetime(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelAuthConfig('https://z.example.com', new ZitadelClientId('app'), redirectUrl: 'https://a.example.com');
    }

    public function testHasTheSharedDefaults(): void
    {
        $config = new ZitadelAuthConfig('https://issuer.example.com', new \Zitadel\Auth\Identifier\ZitadelClientId('app'));

        self::assertSame([], $config->scopes);
        self::assertSame('/', $config->defaultReturnTo);
        self::assertSame(60, $config->leewaySeconds());
    }

    #[\PHPUnit\Framework\Attributes\TestWith(['https://evil.example.com'])]
    #[\PHPUnit\Framework\Attributes\TestWith(['//evil.example.com'])]
    #[\PHPUnit\Framework\Attributes\TestWith(['/\\evil.example.com'])]
    public function testRefusesADefaultReturnAddressOfAnotherSite(string $address): void
    {
        $this->expectException(\Zitadel\Auth\Failure\ZitadelConfigInvalidException::class);

        new ZitadelAuthConfig('https://issuer.example.com', new \Zitadel\Auth\Identifier\ZitadelClientId('app'), defaultReturnTo: $address);
    }
}
