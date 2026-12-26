<?php

declare(strict_types=1);

use Zitadel\Auth\Spec\SpecFixture;

/** @return array{SpecFixture, string} a stored login, and a logout message that the mock server signed */
function zitadelLogoutMessage(string $issuer = 'logout'): array
{
    $app = SpecFixture::stored($issuer);
    $app->visit('/orders');

    return [$app, $app->token(['scope' => 'logout'])];
}

it('ends the session of the user that the message names', function (): void {
    [$app, $message] = zitadelLogoutMessage();

    $response = $app->send('POST', '/auth/backchannel-logout', form: ['logout_token' => $message]);

    expect($response->getStatusCode())->toBe(200)->and($app->get('/orders')->getStatusCode())->toBe(302);
});

it('ends the session of the server session that the message names', function (): void {
    [$app, $message] = zitadelLogoutMessage('sid');

    $app->send('POST', '/auth/backchannel-logout', form: ['logout_token' => $message]);

    expect($app->get('/orders')->getStatusCode())->toBe(302);
});

it('refuses a message that was changed', function (): void {
    [$app, $message] = zitadelLogoutMessage();

    $response = $app->send('POST', '/auth/backchannel-logout', form: ['logout_token' => substr($message, 0, -4) . 'AAAA']);

    expect($response->getStatusCode())->toBe(400)->and($app->get('/orders')->getStatusCode())->toBe(200);
});

it('refuses an access token as a message', function (): void {
    [$app] = zitadelLogoutMessage();

    $response = $app->send('POST', '/auth/backchannel-logout', form: ['logout_token' => $app->token()]);

    expect($response->getStatusCode())->toBe(400);
});

it('refuses a message that was received before', function (): void {
    [$app, $message] = zitadelLogoutMessage();
    $app->send('POST', '/auth/backchannel-logout', form: ['logout_token' => $message]);

    $response = $app->send('POST', '/auth/backchannel-logout', form: ['logout_token' => $message]);

    expect($response->getStatusCode())->toBe(400);
});

it('is not served when sessions cannot be found by user', function (): void {
    $app = SpecFixture::start('logout');

    $response = $app->send('POST', '/auth/backchannel-logout', form: ['logout_token' => $app->token(['scope' => 'logout'])]);

    expect($response->getStatusCode())->toBe(404);
});
