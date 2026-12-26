<?php

declare(strict_types=1);

use Zitadel\Auth\Spec\SpecFixture;

/** A login whose access token is due for a renewal. */
function zitadelExpiring(): SpecFixture
{
    $app = SpecFixture::start('short');
    $app->visit('/orders');

    return $app;
}

it('renews an expiring token', function (): void {
    $app = zitadelExpiring();
    $before = $app->session()->accessToken()->reveal();

    $app->get('/orders');

    expect($app->session()->accessToken()->reveal())->not->toBe($before)
        ->and($app->lastForm('/token')['grant_type'])->toBe('refresh_token');
});

it('keeps a token that is not due', function (): void {
    $app = SpecFixture::start();
    $app->visit('/orders');

    $app->get('/orders');

    expect($app->calls('/token'))->toBe(1);
});

it('renews once for requests that send the same old cookie', function (): void {
    $app = zitadelExpiring();
    $old = $app->cookies;
    $app->get('/orders');
    $calls = $app->calls('/token');
    $app->cookies = $old;

    $app->get('/orders');

    expect($app->calls('/token'))->toBe($calls);
});

it('keeps the session when the server cannot be reached', function (): void {
    $app = zitadelExpiring();
    $app->transport->failNext(1);

    $response = $app->get('/orders');

    expect($response->getStatusCode())->toBe(200)->and($app->cookies)->toHaveKey('__Host-zitadel-session');
});

it('logs the user out when a stored session cannot be renewed any more', function (): void {
    $app = SpecFixture::stored('short');
    $app->visit('/orders');
    $token = $app->session()->tokens->refreshToken;
    $app->auth->tokens->revoke($token ?? throw new \RuntimeException('There is no refresh token.'));

    $response = $app->get('/orders');

    expect($response->getStatusCode())->toBe(302);
});

it('keeps a cookie session while its refused token still lasts', function (): void {
    $app = SpecFixture::start('short');
    $app->visit('/orders');
    $token = $app->session()->tokens->refreshToken;
    $app->auth->tokens->revoke($token ?? throw new \RuntimeException('There is no refresh token.'));

    $response = $app->get('/orders');

    expect($response->getStatusCode())->toBe(200);
});

it('ends a cookie session that cannot be renewed after its token expired', function (): void {
    $app = SpecFixture::start('short');
    $app->visit('/orders');
    $token = $app->session()->tokens->refreshToken;
    $app->auth->tokens->revoke($token ?? throw new \RuntimeException('There is no refresh token.'));
    $app->clock->advance(120);

    $response = $app->get('/orders');

    expect($response->getStatusCode())->toBe(302);
});
