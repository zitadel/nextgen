<?php

declare(strict_types=1);

use Zitadel\Auth\Symfony\Spec\Browser;

it('ends the session in the application and at the server', function (): void {
    $browser = Browser::start();
    $browser->visit('/who');

    $response = $browser->logout();

    expect($response->headers->get('Location'))->toStartWith($browser->server . '/zitadel/endsession?')
        ->and($browser->get('/who')->getStatusCode())->toBe(302);
});

it('comes back from the server to the application', function (): void {
    $browser = Browser::start();
    $browser->visit('/who');

    $location = (string) $browser->logout()->headers->get('Location');
    $response = $browser->get(Browser::atServer($location));

    expect($response->getStatusCode())->toBe(303)->and($response->headers->get('Location'))->toBe('/');
});

it('refuses a logout by a link', function (): void {
    $browser = Browser::start();

    $response = $browser->get('/auth/logout');

    expect($response->getStatusCode())->toBe(405);
});

it('refuses a logout without a CSRF token', function (): void {
    $browser = Browser::start();
    $browser->visit('/who');

    $response = $browser->send('POST', '/auth/logout', ['HTTP_ORIGIN' => Browser::APP]);

    expect($response->getStatusCode())->toBe(403)->and($browser->get('/who')->getStatusCode())->toBe(200);
});

it('refuses a logout from another site', function (): void {
    $browser = Browser::start();
    $browser->visit('/who');

    $response = $browser->send('POST', '/auth/logout', ['HTTP_ORIGIN' => 'https://evil.example.com'], ['_csrf_token' => 'csrf-token']);

    expect($response->getStatusCode())->toBe(403)->and($browser->get('/who')->getStatusCode())->toBe(200);
});
