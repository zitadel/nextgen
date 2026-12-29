<?php

declare(strict_types=1);

use GuzzleHttp\Client;
use Nyholm\Psr7\Factory\Psr17Factory;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Metadata\ZitadelDiscovery;
use Zitadel\Auth\Port\ZitadelHttpClient;
use Zitadel\Auth\Spec\SpecFixture;

it('finds the endpoints of the server', function (): void {
    $app = SpecFixture::start();

    $address = $app->auth->metadata()->endpoint('token_endpoint');

    expect($address->toString())->toBe($app->server . '/zitadel/token');
});

it('fails early for an address without a server', function (): void {
    $app = SpecFixture::start();
    $http = ZitadelHttpClient::from(new Client(['timeout' => 2]), new Psr17Factory());
    $discovery = new ZitadelDiscovery(new ZitadelIssuer('http://127.0.0.1:1/zitadel'), $http, $app->cache);

    expect(SpecFixture::watch(fn() => $discovery->metadata()))->toThrow(ZitadelServerUnavailableException::class);
});

it('reads the document once', function (): void {
    $app = SpecFixture::start();
    $app->auth->metadata();

    $app->auth->metadata();

    expect($app->calls('/.well-known/openid-configuration'))->toBe(1);
});

it('reports a server that cannot be reached', function (): void {
    $app = SpecFixture::start();
    $app->transport->failNext(1);

    expect(SpecFixture::watch(fn() => $app->auth->ready()))->toThrow(ZitadelServerUnavailableException::class);
});

it('reads the document again after an outage', function (): void {
    $app = SpecFixture::start();
    $app->transport->failNext(1);
    expect(SpecFixture::watch(fn() => $app->auth->ready()))->toThrow(ZitadelServerUnavailableException::class);

    $app->auth->ready();

    expect($app->calls('/.well-known/openid-configuration'))->toBe(2);
});

it('reports an issuer that differs by a trailing slash as a configuration error', function (): void {
    $app = SpecFixture::start();
    $other = new ZitadelIssuer($app->server . '/zitadel/');
    $discovery = new ZitadelDiscovery($other, $app->http, $app->cache);

    expect(SpecFixture::watch(fn() => $discovery->metadata()))->toThrow(ZitadelConfigInvalidException::class);
});
