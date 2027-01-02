<?php

declare(strict_types=1);

use Zitadel\Auth\Spec\SpecFixture;

it('logs a user without a session in', function (): void {
    $app = SpecFixture::start();

    $response = $app->visit('/orders');

    expect((string) $response->getBody())->toBe('ada');
});

it('logs a command-line tool in', function (): void {
    $tokens = zitadelLoopback();

    expect($tokens->accessToken->reveal())->toStartWith('eyJ');
});

it('refuses a cookie that was changed', function (): void {
    $app = SpecFixture::start();
    $app->visit('/orders');
    $app->cookies['__Host-zitadel-session'] = substr($app->cookies['__Host-zitadel-session'], 0, -4) . 'AAAA';

    $response = $app->get('/orders');

    expect($response->getStatusCode())->toBe(302);
});

it('sends the browser to the login server with PKCE', function (): void {
    $app = SpecFixture::start();

    $response = $app->get('/auth/login');

    expect($response->getHeaderLine('Location'))->toStartWith($app->server . '/zitadel/authorize?')
        ->toContain('code_challenge_method=S256');
});

it('returns to the page that the user asked for', function (): void {
    $app = SpecFixture::start();
    $callback = $app->callback('/auth/login?return_to=/orders%3Fpage%3D2');

    $response = $app->get($callback);

    expect($response->getHeaderLine('Location'))->toBe('/orders?page=2');
});

it('never returns to another site', function (): void {
    $app = SpecFixture::start();
    $callback = $app->callback('/auth/login?return_to=https://evil.example.com/');

    $response = $app->get($callback);

    expect($response->getHeaderLine('Location'))->toBe('/');
});

it('keeps the session in an encrypted cookie with the shared name', function (): void {
    $app = SpecFixture::start();

    $app->visit('/orders');

    expect($app->cookies)->toHaveKey('__Host-zitadel-session')
        ->and($app->cookies['__Host-zitadel-session'])->not->toMatch('/eyJ[\w-]+\.eyJ/');
});

it('refuses a callback that no login of the browser started', function (): void {
    $app = SpecFixture::start();

    $response = $app->get('/auth/callback?code=c&state=forged');

    expect($response->getStatusCode())->toBe(400);
});

it('refuses a callback that was used before', function (): void {
    $app = SpecFixture::start();
    $callback = $app->callback();
    $cookies = $app->cookies;
    $app->get($callback);
    $app->cookies = $cookies;

    $response = $app->get($callback);

    expect($response->getStatusCode())->toBe(400);
});

it('refuses a login that the login server refused', function (): void {
    $app = SpecFixture::start();
    $callback = (string) preg_replace('/code=[^&]*/', 'error=access_denied', $app->callback());

    $response = $app->get($callback);

    expect($response->getStatusCode())->toBe(403)->and($app->cookies)->not->toHaveKey('__Host-zitadel-session');
});
