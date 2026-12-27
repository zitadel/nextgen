<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Tests;

use Nyholm\Psr7\Factory\Psr17Factory;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Port\ZitadelFileLocker;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Session\ZitadelMemoryStore;
use Zitadel\Auth\Symfony\ZitadelAuthFactory;
use Zitadel\Auth\ZitadelAuthOptions;

final class ZitadelAuthFactoryTest extends TestCase
{
    public function testBuildsTheSettings(): void
    {
        $auth = Fixtures::auth(['scopes' => ' email  profile', 'leeway' => '30']);

        self::assertSame('app', $auth->config->clientId?->value);
        self::assertSame(30, $auth->config->leewaySeconds());
        self::assertCount(2, $auth->config->scopes);
    }

    public function testLeavesWebLoginOffWithoutItsSettings(): void
    {
        $auth = Fixtures::auth(['redirect_url' => null, 'secret' => null, 'session_idle' => null, 'session_max' => null]);

        self::assertNull($auth->config->redirectUrl);
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function wrongSettings(): iterable
    {
        yield 'empty client secret' => [['client_secret' => '']];
        yield 'empty secret' => [['secret' => '']];
        yield 'no session end' => [['session_max' => null]];
        yield 'another callback path' => [['redirect_url' => 'http://localhost/other']];
        yield 'leeway in words' => [['leeway' => 'soon']];
        yield 'a list' => [['issuer' => ['a']]];
    }

    /** @param array<string, mixed> $settings */
    #[DataProvider('wrongSettings')]
    public function testRefusesWrongSettings(array $settings): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        Fixtures::auth($settings);
    }

    public function testKeepsEveryGivenOption(): void
    {
        $given = new ZitadelAuthOptions(mfaAcrValues: ['two'], allowedPrivateHosts: ['idp'], logoutReceivers: [], dpop: DpopKeys::es256());

        $auth = ZitadelAuthFactory::create(
            Fixtures::SETTINGS,
            '/auth/callback',
            Fixtures::issuer(),
            new Psr17Factory(),
            new ZitadelMemoryCache(),
            new ZitadelFileLocker(),
            options: $given,
            store: new ZitadelMemoryStore(),
        );

        self::assertSame(['two'], $auth->options->mfaAcrValues);
        self::assertSame($given->dpop, $auth->options->dpop);
        self::assertSame(['idp'], $auth->options->allowedPrivateHosts);
        self::assertSame([], $auth->options->logoutReceivers);
        self::assertNotNull($auth->options->sessionSource);
    }

    public function testRefusesAProofThatIsNoChecker(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        ZitadelAuthFactory::resource(Fixtures::auth(), ['url' => 'https://api.example.com'], [new \stdClass()]);
    }

    public function testBuildsAResource(): void
    {
        $resource = ZitadelAuthFactory::resource(Fixtures::auth(), ['url' => 'https://api.example.com', 'scopes' => ['a']]);

        self::assertSame('https://api.example.com/.well-known/oauth-protected-resource', $resource->metadataUrl);
        foreach ([[2024], [true], [null], ['']] as $roles) {
            try {
                ZitadelAuthFactory::resource(Fixtures::auth(), ['url' => 'https://api.example.com', 'roles' => $roles]);
                self::fail('a role was left out');
            } catch (ZitadelConfigInvalidException $e) {
                self::assertStringContainsString('resources.roles', $e->getMessage());
            }
        }
    }

    public function testRefusesAnEmptyWebhookKey(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        ZitadelAuthFactory::webhook(Fixtures::auth(), new ZitadelMemoryCache(), '', 300);
    }

    public function testAProjectSelectsTheHostedMode(): void
    {
        $auth = Fixtures::auth([
            'issuer' => null, 'client_id' => null, 'client_secret' => null, 'redirect_url' => null, 'secret' => null,
            'session_idle' => null, 'session_max' => null, 'url' => 'https://id.example.com', 'project_id' => 'abc',
            'project_secret' => 's', 'login_path' => '/sign-in', 'sign_in' => ['team_id' => 'acme'],
        ]);

        self::assertTrue($auth->hosted);
        self::assertSame('/sign-in', $auth->config->loginPath);
        self::assertSame('acme', $auth->config->signIn->teamId);
    }

    public function testLimitsTheTimeOfACall(): void
    {
        self::assertSame(10, ZitadelAuthFactory::httpOptions(['client_id' => 'app'])['max_duration']);
        self::assertSame(5, ZitadelAuthFactory::httpOptions(['project_id' => 'abc'])['max_duration']);
        self::assertSame(2, ZitadelAuthFactory::httpOptions(['project_id' => 'abc', 'proxy_timeout' => '2'])['max_duration']);
    }
}
