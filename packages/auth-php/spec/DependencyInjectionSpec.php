<?php

declare(strict_types=1);

use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Credential\ZitadelSecretCredential;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Grant\ZitadelServiceGrant;
use Zitadel\Auth\Grant\ZitadelTokenClient;
use Zitadel\Auth\Guard\ZitadelGuardInterface;
use Zitadel\Auth\Guard\ZitadelRefuse;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Metadata\ZitadelDiscovery;
use Zitadel\Auth\Port\ZitadelFileLocker;
use Zitadel\Auth\Port\ZitadelServices;
use Zitadel\Auth\Spec\SpecContainer;
use Zitadel\Auth\Spec\SpecFixture;
use Zitadel\Auth\Token\ZitadelServiceTokenSource;

it('builds each part by hand from its interfaces', function (): void {
    $app = SpecFixture::start();
    $issuer = new ZitadelIssuer($app->server . '/zitadel');
    $services = new ZitadelServices($app->http, $app->clock, new \Random\Engine\Secure(), $app->cache, new ZitadelFileLocker(), $app->logger);
    $client = new ZitadelTokenClient(
        $services,
        new ZitadelDiscovery($issuer, $app->http, $app->cache),
        new ZitadelSecretCredential(new ZitadelClientId('test-client'), new ZitadelSecret(SpecFixture::CLIENT_SECRET)),
    );

    $token = new ZitadelServiceTokenSource($client, new ZitadelServiceGrant(), $app->clock)->token();

    expect($token->reveal())->toStartWith('eyJ');
});

it('builds the parts in a container', function (): void {
    $app = SpecFixture::start();
    $issuer = new ZitadelIssuer($app->server . '/zitadel');
    $container = new SpecContainer([
        ZitadelServices::class => static fn(): ZitadelServices => new ZitadelServices(
            $app->http,
            $app->clock,
            new \Random\Engine\Secure(),
            $app->cache,
            new ZitadelFileLocker(),
            $app->logger,
        ),
        ZitadelTokenClient::class => static fn(SpecContainer $c): ZitadelTokenClient => new ZitadelTokenClient(
            $c->make(ZitadelServices::class),
            new ZitadelDiscovery($issuer, $app->http, $app->cache),
            new ZitadelSecretCredential(new ZitadelClientId('test-client'), new ZitadelSecret(SpecFixture::CLIENT_SECRET)),
        ),
        ZitadelServiceTokenSource::class => static fn(SpecContainer $c): ZitadelServiceTokenSource => new ZitadelServiceTokenSource(
            $c->make(ZitadelTokenClient::class),
            new ZitadelServiceGrant(),
            $app->clock,
        ),
    ]);

    $token = $container->make(ZitadelServiceTokenSource::class)->token();

    expect($token->reveal())->toStartWith('eyJ');
});

it('uses a guard of the application like its own', function (): void {
    $app = SpecFixture::start();
    $app->protect('/closed', new class implements ZitadelGuardInterface {
        public function decide(ServerRequestInterface $request): ZitadelRefuse
        {
            return new ZitadelRefuse(418, ZitadelErrorCode::PermissionMissing);
        }
    });

    $response = $app->get('/closed');

    expect($response->getStatusCode())->toBe(418);
});
