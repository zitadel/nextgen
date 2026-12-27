<?php

declare(strict_types=1);

use Illuminate\Foundation\Application;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Laravel\Spec\SpecFixture;
use Zitadel\Auth\ZitadelAuth;

function zitadelOrders(): SpecFixture
{
    return SpecFixture::start(bindings: static function (Application $app): void {
        $app->bind('orders-api', static fn() => $app->make(ZitadelAuth::class)
            ->resource(new ZitadelResourceUrl(SpecFixture::API)));
    });
}

it('lets a user with the role pass', function (): void {
    $app = zitadelOrders();
    $app->visit('/orders');

    expect($app->get('/admin')->getStatusCode())->toBe(200);
});

it('refuses a user without the role', function (): void {
    $app = zitadelOrders();
    $app->visit('/orders');

    expect($app->get('/owner')->getStatusCode())->toBe(403);
});

it('asks for a stronger login', function (): void {
    $app = zitadelOrders();
    $app->visit('/orders');

    $response = $app->send('POST', '/submit');

    expect($response->getStatusCode())->toBe(401)
        ->and($response->headers->get('WWW-Authenticate'))->toContain('insufficient_user_authentication');
});

it('sends a browser with a weak login to a new login', function (): void {
    $app = zitadelOrders();
    $app->visit('/orders');

    expect($app->get('/mfa')->headers->get('Location'))->toContain('acr_values=mfa');
});

it('accepts the access token of the login at an API', function (): void {
    $app = zitadelOrders();
    $app->visit('/orders');
    $token = $app->app->make(ZitadelAuth::class)->sessions->load(
        new GuzzleHttp\Psr7\ServerRequest('GET', '/')->withCookieParams($app->cookies),
    )?->accessToken()->reveal();
    $app->cookies = [];

    $response = $app->send('GET', '/api/orders', ['HTTP_AUTHORIZATION' => 'Bearer ' . $token]);

    expect($response->getStatusCode())->toBe(200);
});

it('refuses a broken or missing token at an API', function (string $authorization): void {
    $app = zitadelOrders();

    $response = $app->send('GET', '/api/orders', ['HTTP_AUTHORIZATION' => $authorization]);

    expect($response->getStatusCode())->toBe(401)->and($response->headers->get('WWW-Authenticate'))->toStartWith('Bearer');
})->with(['Bearer broken', '']);
