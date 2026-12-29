<?php

declare(strict_types=1);

use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Spec\SpecFixture;

/**
 * @param list<ZitadelRole> $roles
 * @param list<ZitadelScope> $scopes
 */
function zitadelApi(string $issuer = 'zitadel', array $roles = [], array $scopes = []): SpecFixture
{
    $app = SpecFixture::start($issuer);
    $app->protect('/api', $app->auth->resource(new ZitadelResourceUrl(SpecFixture::API), roles: $roles, scopes: $scopes));
    $app->visit('/orders');

    return $app;
}

function zitadelBearer(SpecFixture $app, string $token): \Psr\Http\Message\ResponseInterface
{
    $app->cookies = [];

    return $app->send('GET', '/api', ['Authorization' => 'Bearer ' . $token]);
}

it('accepts an unchanged token', function (): void {
    $app = zitadelApi();
    $token = $app->session()->accessToken()->reveal();

    $response = zitadelBearer($app, $token);

    expect((string) $response->getBody())->toBe('ada');
});

it('asks the login server for nothing but its keys', function (): void {
    $app = zitadelApi();
    $token = $app->session()->accessToken()->reveal();

    zitadelBearer($app, $token);

    expect($app->calls('/introspect'))->toBe(0);
});

it('refuses a changed token', function (): void {
    $app = zitadelApi();
    $token = $app->session()->accessToken()->reveal();

    $response = zitadelBearer($app, substr($token, 0, -4) . 'AAAA');

    expect($response->getHeaderLine('WWW-Authenticate'))->toContain('error="invalid_token"');
});

it('refuses an expired token', function (): void {
    $app = zitadelApi();
    $token = $app->session()->accessToken()->reveal();
    $app->clock->advance(3700);

    $response = zitadelBearer($app, $token);

    expect($response->getStatusCode())->toBe(401);
});

it('refuses a token for another API', function (): void {
    $app = zitadelApi();
    $app->protect('/api', $app->auth->resource(new ZitadelResourceUrl('https://other.example.com')));
    $token = $app->session()->accessToken()->reveal();

    $response = zitadelBearer($app, $token);

    expect($response->getStatusCode())->toBe(401);
});

it('refuses a request without a token and names the metadata', function (): void {
    $app = zitadelApi();

    $app->cookies = [];
    $response = $app->send('GET', '/api');

    expect($response->getHeaderLine('WWW-Authenticate'))
        ->toBe('Bearer resource_metadata="https://orders.example.com/.well-known/oauth-protected-resource"');
});

it('refuses a token in the address', function (): void {
    $app = zitadelApi();

    $response = $app->send('GET', '/api?access_token=x');

    expect($response->getStatusCode())->toBe(400);
});

it('refuses a caller without the role', function (): void {
    $app = zitadelApi(roles: [new ZitadelRole('owner')]);
    $token = $app->session()->accessToken()->reveal();

    $response = zitadelBearer($app, $token);

    expect($response->getStatusCode())->toBe(403);
});

it('lets a caller with the scope pass', function (): void {
    $app = zitadelApi('scoped', scopes: [new ZitadelScope('orders:read')]);
    $token = $app->session()->accessToken()->reveal();

    $response = zitadelBearer($app, $token);

    expect($response->getStatusCode())->toBe(200);
});

it('refuses a caller without the scope', function (): void {
    $app = zitadelApi('scoped', scopes: [new ZitadelScope('orders:write')]);
    $token = $app->session()->accessToken()->reveal();

    $response = zitadelBearer($app, $token);

    expect($response->getHeaderLine('WWW-Authenticate'))->toContain('error="insufficient_scope", scope="orders:write"');
});

it('publishes the metadata of the API', function (): void {
    $app = SpecFixture::start();

    $document = $app->auth->resource(new ZitadelResourceUrl(SpecFixture::API))->document()->jsonSerialize();

    expect($document)->toMatchArray(['resource' => SpecFixture::API, 'authorization_servers' => [$app->server . '/zitadel']]);
});

it('accepts a token for this API and refuses one for another', function (): void {
    $app = zitadelApi();
    $token = $app->session()->accessToken()->reveal();
    $app->protect('/other', $app->auth->resource(new ZitadelResourceUrl('https://other.example.com')));

    expect($app->send('GET', '/api', ['Authorization' => 'Bearer ' . $token])->getStatusCode())->toBe(200)
        ->and($app->send('GET', '/other', ['Authorization' => 'Bearer ' . $token])->getStatusCode())->toBe(401);
});
