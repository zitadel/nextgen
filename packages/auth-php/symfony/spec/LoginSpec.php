<?php

declare(strict_types=1);

use Zitadel\Auth\Symfony\Spec\Browser;

it('logs in a user who has no session', function (): void {
    $browser = Browser::start();

    $response = $browser->visit('/who');

    expect($response->getStatusCode())->toBe(200)->and($response->getContent())->toBe('ada ROLE_USER');
});

it('asks the server with PKCE', function (): void {
    $browser = Browser::start();

    $login = (string) $browser->get('/who')->headers->get('Location');
    $authorize = (string) $browser->get($login)->headers->get('Location');

    expect($authorize)->toContain('code_challenge=')->toContain('code_challenge_method=S256');
});

it('answers 401 to a guest that is not a browser', function (): void {
    $browser = Browser::start();

    $response = $browser->send('POST', '/who', ['HTTP_ACCEPT' => 'application/json']);

    expect($response->getStatusCode())->toBe(401);
});

it('leaves a public page to guests', function (): void {
    $browser = Browser::start();

    $response = $browser->get('/open');

    expect($response->getContent())->toBe('guest');
});

it('does not loop when the login itself is not public', function (): void {
    $browser = Browser::start();

    $response = $browser->get('/auth/unknown');

    expect($response->getStatusCode())->toBe(404);
});

it('refuses a callback that no login of the browser started', function (): void {
    $browser = Browser::start();

    $response = $browser->get('/auth/callback?code=c&state=forged');

    expect($response->getStatusCode())->toBe(400)->and($browser->cookies)->toBe([]);
});

it('refuses a firewall that keeps the user in the PHP session', function (): void {
    $browser = Browser::start(stateless: false);

    $response = $browser->get('/who');

    expect($response->getStatusCode())->toBe(500);
});

it('refuses a callback path that is not the one of the redirect address', function (): void {
    $browser = Browser::start(['redirect_url' => 'http://localhost/other/callback']);

    $response = $browser->get('/who');

    expect($response->getStatusCode())->toBe(500);
});

it('refuses a client secret that is set and empty', function (): void {
    $browser = Browser::start(['client_secret' => '']);

    $response = $browser->get('/who');

    expect($response->getStatusCode())->toBe(500);
});
