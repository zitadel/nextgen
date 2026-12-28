<?php

declare(strict_types=1);

use Illuminate\Auth\Events\Logout;
use Illuminate\Contracts\Events\Dispatcher;
use Zitadel\Auth\Laravel\Spec\SpecFixture;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\ZitadelAuthOptions;

it('ends the session in the application and at the server', function (): void {
    $app = SpecFixture::start();
    $app->visit('/orders');

    $response = $app->logout();

    expect($response->headers->get('Location'))->toStartWith($app->server . '/zitadel/endsession?')
        ->and($app->get('/orders')->getStatusCode())->toBe(302);
});

it('comes back from the server to the application', function (): void {
    $app = SpecFixture::start();
    $app->visit('/orders');

    $location = (string) $app->logout()->headers->get('Location');
    $response = $app->get(SpecFixture::atServer($location));

    expect($response->getStatusCode())->toBe(303)->and($response->headers->get('Location'))->toBe('/');
});

it('stays logged out when the session was due for a renewal', function (): void {
    $clock = new ZitadelFixedClock(time());
    $app = SpecFixture::start(bindings: static function ($laravel) use ($clock): void {
        $laravel->instance(ZitadelAuthOptions::class, new ZitadelAuthOptions(clock: $clock));
    });
    $app->visit('/orders');
    $clock->advance(120);

    $app->logout();

    expect($app->get('/orders')->getStatusCode())->toBe(302);
});

it('tells the listeners of Laravel about the logout', function (): void {
    $app = SpecFixture::start();
    $app->visit('/orders');
    $seen = new ArrayObject();
    $app->app->make(Dispatcher::class)->listen(Logout::class, static function (Logout $event) use ($seen): void {
        $seen->append($event->user->getAuthIdentifier());
    });

    $app->logout();

    expect($seen->getArrayCopy())->toBe(['ada']);
});

it('refuses a logout by a link', function (): void {
    $app = SpecFixture::start();

    $response = $app->get('/auth/logout');

    expect($response->getStatusCode())->toBe(404);
});

it('refuses a logout without the CSRF token of Laravel', function (): void {
    $app = SpecFixture::start();
    $app->visit('/orders');

    $response = $app->send('POST', '/auth/logout');

    expect($response->getStatusCode())->toBe(419)->and($app->get('/orders')->getStatusCode())->toBe(200);
});
