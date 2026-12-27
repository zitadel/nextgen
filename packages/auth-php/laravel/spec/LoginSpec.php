<?php

declare(strict_types=1);

use Illuminate\Auth\Events\Login;
use Illuminate\Contracts\Events\Dispatcher;
use Zitadel\Auth\Laravel\Spec\SpecFixture;

it('logs in a user who has no session', function (): void {
    $app = SpecFixture::start();

    $response = $app->visit('/orders');

    expect($response->getStatusCode())->toBe(200)->and($response->getContent())->toBe('"ada"');
});

it('sends a guest of auth:zitadel to the login and back', function (): void {
    $app = SpecFixture::start();

    $response = $app->visit('/account');

    expect($response->getContent())->toBe('"ada"');
});

it('answers 401 to a guest that is not a browser', function (): void {
    $app = SpecFixture::start();

    $response = $app->send('POST', '/submit', ['HTTP_ACCEPT' => 'application/json']);

    expect($response->getStatusCode())->toBe(401);
});

it('tells the listeners of Laravel about the login', function (): void {
    $app = SpecFixture::start();
    $seen = new ArrayObject();
    $app->app->make(Dispatcher::class)->listen(Login::class, static function (Login $event) use ($seen): void {
        $seen->append($event->guard);
    });

    $app->visit('/orders');

    expect($seen->getArrayCopy())->toBe(['zitadel']);
});

it('refuses a callback that no login of the browser started', function (): void {
    $app = SpecFixture::start();

    $response = $app->get('/auth/callback?code=c&state=forged');

    expect($response->getStatusCode())->toBe(400);
});
