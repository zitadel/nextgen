<?php

declare(strict_types=1);

use Symfony\Component\HttpClient\HttpClient;
use Zitadel\Auth\Symfony\Port\ZitadelSymfonySessionStore;
use Zitadel\Auth\Symfony\Spec\Browser;

/** A pool that keeps its entries between two requests of the application. */
function zitadelStored(): Browser
{
    return Browser::start(
        ['session_store' => ZitadelSymfonySessionStore::class, 'cache' => 'spec.pool'],
        ['spec.pool' => Zitadel\Auth\Symfony\Spec\SpecPool::class],
        issuer: 'logout',
    );
}

function zitadelLogoutToken(string $server): string
{
    $answer = HttpClient::create(['timeout' => 30])->request('POST', $server . '/logout/token', ['body' => [
        'grant_type' => 'client_credentials',
        'client_id' => 'test-client',
        'client_secret' => 'test-client-secret',
        'scope' => 'logout',
    ]])->toArray();
    $token = $answer['access_token'] ?? null;

    return is_string($token) ? $token : throw new RuntimeException('The mock server gave no logout message.');
}

it('ends the session that the server names, without a CSRF token', function (): void {
    $browser = zitadelStored();
    $browser->visit('/who');
    $token = zitadelLogoutToken($browser->server);

    $response = $browser->send('POST', '/auth/backchannel-logout', form: ['logout_token' => $token]);

    expect($response->getStatusCode())->toBe(200)->and($browser->get('/who')->getStatusCode())->toBe(302);
});

it('refuses a logout message that was changed', function (): void {
    $browser = zitadelStored();
    $browser->visit('/who');

    $response = $browser->send('POST', '/auth/backchannel-logout', form: ['logout_token' => zitadelLogoutToken($browser->server) . 'x']);

    expect($response->getStatusCode())->toBe(400)->and($browser->get('/who')->getStatusCode())->toBe(200);
});
