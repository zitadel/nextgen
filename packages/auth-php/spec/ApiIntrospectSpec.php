<?php

declare(strict_types=1);

use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Spec\SpecFixture;

/** An API that asks the login server about every token. */
function zitadelRemoteApi(?\DateInterval $cacheFor = null): SpecFixture
{
    $app = SpecFixture::start('jobs');
    $app->protect('/api', $app->auth->resource(
        new ZitadelResourceUrl(SpecFixture::API),
        callers: [ZitadelPrincipalKind::Service],
        verifier: $app->auth->verifiers->remote($cacheFor),
    ));

    return $app;
}

it('accepts a token that the server calls active', function (): void {
    $app = zitadelRemoteApi();

    $response = $app->send('GET', '/api', ['Authorization' => 'Bearer ' . $app->token(['resource' => SpecFixture::API])]);

    expect((string) $response->getBody())->toBe('test-client')->and($app->calls('/introspect'))->toBe(1);
});

it('refuses a token that the server does not know', function (): void {
    $app = zitadelRemoteApi();

    $response = $app->send('GET', '/api', ['Authorization' => 'Bearer unknown']);

    expect($response->getStatusCode())->toBe(401);
});

it('refuses an active token for another API', function (): void {
    $app = zitadelRemoteApi();

    $response = $app->send('GET', '/api', ['Authorization' => 'Bearer ' . $app->token(['resource' => 'https://other.example.com'])]);

    expect($response->getStatusCode())->toBe(401);
});

it('answers 503 when the server cannot be asked', function (): void {
    $app = zitadelRemoteApi();
    $token = $app->token(['resource' => SpecFixture::API]);
    $app->auth->ready();
    $app->transport->failNext(1);

    $response = $app->send('GET', '/api', ['Authorization' => 'Bearer ' . $token]);

    expect($response->getStatusCode())->toBe(503);
});

it('asks again for every request', function (): void {
    $app = zitadelRemoteApi();
    $headers = ['Authorization' => 'Bearer ' . $app->token(['resource' => SpecFixture::API])];
    $app->send('GET', '/api', $headers);

    $app->send('GET', '/api', $headers);

    expect($app->calls('/introspect'))->toBe(2);
});

it('reuses an answer for the given time', function (): void {
    $app = zitadelRemoteApi(new \DateInterval('PT1M'));
    $headers = ['Authorization' => 'Bearer ' . $app->token(['resource' => SpecFixture::API])];
    $app->send('GET', '/api', $headers);

    $app->send('GET', '/api', $headers);

    expect($app->calls('/introspect'))->toBe(1);
});
