<?php

declare(strict_types=1);

use Zitadel\Auth\Spec\SpecFixture;

function zitadelLoggedIn(): SpecFixture
{
    $app = SpecFixture::start();
    $app->visit('/orders');

    return $app;
}

it('sends the browser to the server to end the session there', function (): void {
    $app = zitadelLoggedIn();

    $response = $app->send('POST', '/auth/logout');

    expect($response->getHeaderLine('Location'))->toStartWith($app->server . '/zitadel/endsession?')->toContain('id_token_hint=');
});

it('ends the session of the application', function (): void {
    $app = zitadelLoggedIn();

    $app->send('POST', '/auth/logout');

    expect($app->cookies)->not->toHaveKey('__Host-zitadel-session');
});

it('comes back from the server to the application', function (): void {
    $app = zitadelLoggedIn();
    $location = $app->send('POST', '/auth/logout?return_to=/bye')->getHeaderLine('Location');

    $response = $app->get(SpecFixture::follow($location));

    expect($response->getHeaderLine('Location'))->toBe('/bye');
});

it('refuses an answer that no logout of the browser started', function (): void {
    $app = SpecFixture::start();

    $response = $app->get('/auth/logout/callback?state=forged');

    expect($response->getStatusCode())->toBe(400);
});

it('refuses a logout by a link', function (): void {
    $app = zitadelLoggedIn();

    $response = $app->get('/auth/logout');

    expect($response->getStatusCode())->toBe(404)->and($app->cookies)->toHaveKey('__Host-zitadel-session');
});

it('ends the session in the application and at the server', function (): void {
    $app = zitadelLoggedIn();

    $response = $app->send('POST', '/auth/logout');

    expect($response->getHeaderLine('Location'))->toStartWith($app->server . '/zitadel/endsession?')->and($app->get('/orders')->getStatusCode())->toBe(302);
});
