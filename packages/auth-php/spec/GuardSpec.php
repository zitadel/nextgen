<?php

declare(strict_types=1);

use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Spec\SpecFixture;

it('sends a browser without a session to the login page', function (): void {
    $app = SpecFixture::start();

    $response = $app->get('/orders?page=2');

    expect($response->getHeaderLine('Location'))->toBe('/auth/login?return_to=%2Forders%3Fpage%3D2');
});

it('sends a request for JSON without a session to the login page', function (): void {
    $app = SpecFixture::start();

    $response = $app->send('GET', '/orders', ['Accept' => 'application/json']);

    expect($response->getStatusCode())->toBe(302);
});

it('answers 401 to a request that is no page', function (): void {
    $app = SpecFixture::start();

    $response = $app->send('POST', '/orders', ['Accept' => 'application/json']);

    expect($response->getStatusCode())->toBe(401);
});

it('lets a role of the team pass', function (): void {
    $app = SpecFixture::start();
    $guards = $app->auth->guards;
    $app->protect('/admin', $guards->all($guards->login(), $guards->role(new ZitadelRole('admin'), new ZitadelTeamId('acme'))));
    $app->visit('/orders');

    $response = $app->get('/admin');

    expect($response->getStatusCode())->toBe(200);
});

it('refuses a role of another team', function (): void {
    $app = SpecFixture::start();
    $guards = $app->auth->guards;
    $app->protect('/admin', $guards->all($guards->login(), $guards->role(new ZitadelRole('admin'), new ZitadelTeamId('beta'))));
    $app->visit('/orders');

    $response = $app->get('/admin');

    expect($response->getStatusCode())->toBe(403);
});

it('names the scope that is missing', function (): void {
    $app = SpecFixture::start();
    $guards = $app->auth->guards;
    $app->protect('/reports', $guards->all($guards->login(), $guards->scope(new ZitadelScope('reports:read'))));
    $app->visit('/orders');

    $response = $app->get('/reports');

    expect($response->getHeaderLine('WWW-Authenticate'))->toBe('Bearer error="insufficient_scope", scope="reports:read"');
});

it('refuses every request of a guard without a part', function (): void {
    $app = SpecFixture::start();
    $app->protect('/nothing', $app->auth->guards->all());
    $app->visit('/orders');

    $response = $app->get('/nothing');

    expect($response->getStatusCode())->toBe(403);
});

it('lets the session of the user pass an API guard', function (): void {
    $app = SpecFixture::start();
    $app->protect('/api/me', $app->auth->guards->reject());
    $app->visit('/orders');

    $response = $app->get('/api/me');

    expect((string) $response->getBody())->toBe('ada');
});

it('starts no login at an API guard', function (): void {
    $app = SpecFixture::start();
    $app->protect('/api/me', $app->auth->guards->reject());

    $response = $app->get('/api/me');

    expect($response->getStatusCode())->toBe(401);
});

it('refuses a service where only users may call', function (): void {
    $app = SpecFixture::start();
    $app->protect('/api', $app->auth->resource(new ZitadelResourceUrl(SpecFixture::API)));

    $response = $app->send('GET', '/api', ['Authorization' => 'Bearer ' . $app->token()]);

    expect($response->getStatusCode())->toBe(403);
});
