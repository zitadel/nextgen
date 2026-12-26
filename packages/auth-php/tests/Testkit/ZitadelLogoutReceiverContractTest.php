<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Testkit;

use Nyholm\Psr7\Factory\Psr17Factory;
use Nyholm\Psr7\ServerRequest;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Config\ZitadelLifetime;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Logout\ZitadelLogoutReceiverInterface;
use Zitadel\Auth\Port\ZitadelHttp;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Session\ZitadelMemoryStore;
use Zitadel\Auth\Session\ZitadelStoredSession;
use Zitadel\Auth\Testkit\ZitadelFakeIssuer;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Testkit\ZitadelLogoutReceiverContract;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

final class ZitadelLogoutReceiverContractTest extends ZitadelLogoutReceiverContract
{
    #[\Override]
    protected function createReceiver(): ZitadelLogoutReceiverInterface
    {
        $issuer = ZitadelFakeIssuer::create();
        $secrets = [new ZitadelSecret(str_repeat('k', 32))];
        $lifetime = new ZitadelLifetime(new \DateInterval('PT1H'), new \DateInterval('PT8H'));
        $config = new ZitadelAuthConfig(
            $issuer->issuer,
            new ZitadelClientId('app'),
            new ZitadelSecret('client-secret'),
            'https://app.example.com/auth/callback',
            $secrets,
            $lifetime,
        );
        $store = new ZitadelStoredSession(new ZitadelMemoryStore(), new ZitadelSealer($secrets), $lifetime, new ZitadelFixedClock());
        $options = new ZitadelAuthOptions(sessionSource: $store);

        return new ZitadelAuth($config, ZitadelHttp::from($issuer->httpClient(), new Psr17Factory()), new ZitadelMemoryCache(), $options)->logout->backChannel();
    }

    #[\Override]
    protected function createRequest(string $body): ServerRequestInterface
    {
        return new ServerRequest('POST', 'https://app.example.com/', ['Content-Type' => 'application/x-www-form-urlencoded'], $body);
    }
}
