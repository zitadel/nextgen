<?php

declare(strict_types=1);

use GuzzleHttp\Client;
use Illuminate\Foundation\Application;
use Zitadel\Auth\Laravel\Port\ZitadelLaravelSessionStore;
use Zitadel\Auth\Laravel\Spec\SpecFixture;
use Zitadel\Auth\Session\ZitadelUserSessionStoreInterface;

function zitadelStored(): SpecFixture
{
    return SpecFixture::start('logout', static function (Application $app): void {
        $app->singleton(ZitadelUserSessionStoreInterface::class, ZitadelLaravelSessionStore::class);
    });
}

function zitadelLogoutToken(string $server): string
{
    $answer = new Client(['timeout' => 30])->post($server . '/logout/token', ['form_params' => [
        'grant_type' => 'client_credentials',
        'client_id' => 'test-client',
        'client_secret' => 'test-client-secret',
        'scope' => 'logout',
    ]]);
    $body = json_decode((string) $answer->getBody(), true, 8, JSON_THROW_ON_ERROR);
    $token = is_array($body) ? ($body['access_token'] ?? null) : null;

    return is_string($token) ? $token : throw new RuntimeException('The mock server gave no logout message.');
}

it('ends the session that the server names, without a CSRF token', function (): void {
    $app = zitadelStored();
    $app->visit('/orders');
    $token = zitadelLogoutToken($app->server);

    $response = $app->send('POST', '/auth/backchannel-logout', form: ['logout_token' => $token]);

    expect($response->getStatusCode())->toBe(200)->and($app->get('/orders')->getStatusCode())->toBe(302);
});

it('refuses a logout message that was changed', function (): void {
    $app = zitadelStored();
    $app->visit('/orders');

    $response = $app->send('POST', '/auth/backchannel-logout', form: ['logout_token' => zitadelLogoutToken($app->server) . 'x']);

    expect($response->getStatusCode())->toBe(400)->and($app->get('/orders')->getStatusCode())->toBe(200);
});
