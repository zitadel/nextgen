<?php

declare(strict_types=1);

use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Identifier\ZitadelProjectId;
use Zitadel\Auth\Session\ZitadelHostedSession;
use Zitadel\Auth\Spec\SpecFixture;
use Zitadel\Auth\Spec\SpecParts;
use Zitadel\Auth\Spec\SpecSessionApi;

const ZITADEL_PROJECT_SECRET = 'project-secret';

/** @return array{SpecFixture, SpecSessionApi} an application whose users log in with the web components */
function zitadelHosted(string $project = 'project-1'): array
{
    $app = SpecFixture::start(options: static fn(SpecParts $p): array => [
        'sessionSource' => new ZitadelHostedSession(
            new ZitadelProjectId('project-1'),
            new ZitadelSecret(ZITADEL_PROJECT_SECRET),
            $p->http,
            $p->clock,
        ),
    ]);
    $api = new SpecSessionApi($project);
    $app->router->paths['/zitadel/api/v1/'] = $api;
    $app->cookies['__Host-zitadel_session_project-1'] = 'hosted-token';

    return [$app, $api];
}

it('names the signed-in user', function (): void {
    [$app] = zitadelHosted();

    $response = $app->get('/orders');

    expect((string) $response->getBody())->toBe('ada');
});

it('asks the server who the user is', function (): void {
    [$app, $api] = zitadelHosted();

    $response = $app->get('/orders');

    expect((string) $response->getBody())->toBe('ada')->and($api->requests)->not->toBeEmpty();
});

it('copies the session of the server through the proxy', function (): void {
    [$app] = zitadelHosted();
    $app->cookies = ['__Host-zitadel_session' => 'hosted-token'];

    $response = $app->send('GET', '/__nextgen/api/v1/projects/project-1/sessions/me');

    expect($response->getHeader('Set-Cookie')[0])->toStartWith('__Host-zitadel_session_project-1=hosted-token; ');
});

it('sends a visitor to the login page of the application', function (): void {
    [$app] = zitadelHosted();
    $app->cookies = [];

    $response = $app->get('/orders');

    expect($response->getHeaderLine('Location'))->toBe('/login?next=%2Forders');
});

it('asks ZITADEL again at the next request', function (): void {
    [$app, $api] = zitadelHosted();
    $app->get('/orders');
    $api->live = false;

    $response = $app->get('/orders');

    expect($response->getStatusCode())->toBe(302);
});

it('refuses a session of another project', function (): void {
    [$app] = zitadelHosted('project-2');

    $response = $app->get('/orders');

    expect($response->getStatusCode())->toBe(302);
});

it('ends the session on logout', function (): void {
    [$app, $api] = zitadelHosted();

    $app->send('POST', '/auth/logout');

    expect($api->live)->toBeFalse()->and($app->cookies)->not->toHaveKey('__Host-zitadel_session_project-1');
});

it('serves no login of its own', function (): void {
    [$app] = zitadelHosted();

    $response = $app->get('/auth/login');

    expect($response->getStatusCode())->toBe(404);
});

it('passes the calls of the web components on to ZITADEL', function (): void {
    [$app, $api] = zitadelHosted();

    $response = $app->send('GET', '/__nextgen/api/v1/projects/project-1/sessions/me');

    expect($response->getStatusCode())->toBe(200)->and($api->requests)->toHaveCount(1);
});

it('keeps the project secret away from other calls of the browser', function (): void {
    [$app, $api] = zitadelHosted();

    $app->send('GET', '/__nextgen/api/v1/projects/project-1/sessions/me');

    expect($api->requests[0]->getHeaderLine('Authorization'))->toBe('');
});
