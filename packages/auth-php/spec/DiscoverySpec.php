<?php

declare(strict_types=1);

use Zitadel\Auth\Failure\ZitadelIssuerMismatchException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Metadata\ZitadelDiscovery;
use Zitadel\Auth\Spec\SpecFixture;

it('finds every address from the issuer', function (): void {
    $app = SpecFixture::start();

    $address = $app->auth->metadata()->endpoint('token_endpoint');

    expect($address->toString())->toBe($app->server . '/zitadel/token');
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

it('refuses a document that names another issuer', function (): void {
    $app = SpecFixture::start();
    // With a slash at the end, the same server answers with another name than the one asked for.
    $other = new ZitadelIssuer($app->server . '/zitadel/');
    $discovery = new ZitadelDiscovery($other, $app->http, $app->cache);

    expect(SpecFixture::watch(fn() => $discovery->metadata()))->toThrow(ZitadelIssuerMismatchException::class);
});
