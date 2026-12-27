<?php

declare(strict_types=1);

use Zitadel\Auth\Symfony\Spec\Browser;

const ZITADEL_ORDERS = ['orders' => ['url' => 'https://orders.example.com']];

it('refuses a user without the permission', function (string $path): void {
    $browser = Browser::start();
    $browser->visit('/who');

    expect($browser->get($path)->getStatusCode())->toBe(403);
})->with(['/owner-area', '/team/other']);

it('lets a user with the role pass', function (string $path): void {
    $browser = Browser::start();
    $browser->visit('/who');

    expect($browser->get($path)->getStatusCode())->toBe(200);
})->with(['/admin', '/team/acme']);

it('names the missing scope', function (): void {
    $browser = Browser::start();
    $browser->visit('/who');

    $response = $browser->get('/scoped');

    expect($response->getStatusCode())->toBe(403)
        ->and($response->headers->get('WWW-Authenticate'))->toContain('insufficient_scope')->toContain('orders:refund');
});

it('asks for a stronger login', function (string $path): void {
    $browser = Browser::start();
    $browser->visit('/who');

    $response = $browser->get($path);

    expect($response->getStatusCode())->toBe(401)
        ->and($response->headers->get('WWW-Authenticate'))->toContain('insufficient_user_authentication');
})->with(['/mfa', '/strong']);

it('accepts the access token of the login at an API', function (): void {
    $browser = Browser::start(['resources' => ['orders' => ['url' => 'https://orders.example.com', 'audiences' => ['test-client']]]]);
    $token = $browser->accessToken();

    $response = $browser->send('GET', '/api/orders', ['HTTP_AUTHORIZATION' => 'Bearer ' . $token]);

    expect($response->getStatusCode())->toBe(200)->and($response->getContent())->toBe('ada ROLE_USER');
});

it('refuses a token without the scope of the API', function (): void {
    $browser = Browser::start(['resources' => ['orders' => [
        'url' => 'https://orders.example.com',
        'audiences' => ['test-client'],
        'scopes' => ['orders:refund'],
    ]]]);
    $token = $browser->accessToken();

    $response = $browser->send('GET', '/api/orders', ['HTTP_AUTHORIZATION' => 'Bearer ' . $token]);

    expect($response->getStatusCode())->toBe(403)
        ->and($response->headers->get('WWW-Authenticate'))->toContain('insufficient_scope');
});

it('refuses a broken or missing token at an API', function (?string $authorization): void {
    $browser = Browser::start(['resources' => ZITADEL_ORDERS]);

    $response = $browser->send('GET', '/api/orders', $authorization === null ? [] : ['HTTP_AUTHORIZATION' => $authorization]);

    expect($response->getStatusCode())->toBe(401)
        ->and($response->headers->get('WWW-Authenticate'))->toStartWith('Bearer')->toContain('resource_metadata=');
})->with(['Bearer broken', null]);

it('refuses a token in the query of an API', function (): void {
    $browser = Browser::start(['resources' => ZITADEL_ORDERS]);

    $response = $browser->get('/api/orders?access_token=abc');

    expect($response->getStatusCode())->toBe(400);
});

it('publishes the metadata of an API', function (): void {
    $browser = Browser::start(['resources' => ZITADEL_ORDERS]);

    $response = $browser->get('/.well-known/oauth-protected-resource');

    expect($response->getStatusCode())->toBe(200)->and($response->getContent())->toContain('"resource":"https://orders.example.com"');
});

it('gives 503 when the decision point does not answer', function (): void {
    $browser = Browser::start(['authzen' => ['endpoint' => 'http://localhost:1']]);
    $browser->visit('/who');

    expect($browser->get('/action')->getStatusCode())->toBe(503);
});
