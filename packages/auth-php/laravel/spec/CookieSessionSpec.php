<?php

declare(strict_types=1);

use Illuminate\Foundation\Application;
use Zitadel\Auth\Laravel\Port\ZitadelLaravelSessionStore;
use Zitadel\Auth\Laravel\Spec\SpecFixture;
use Zitadel\Auth\Session\ZitadelUserSessionStoreInterface;

it('keeps the cookie readable for the other libraries', function (): void {
    $app = SpecFixture::start();

    $app->visit('/orders');

    expect($app->cookies)->toHaveKey('zitadel-session')
        ->and($app->cookies['zitadel-session'])->not->toStartWith('eyJpdiI6');
});

it('renews an expiring token', function (): void {
    $app = SpecFixture::start('short');
    $app->visit('/orders');
    $before = $app->cookies['zitadel-session'];

    $response = $app->get('/orders');

    expect($response->getContent())->toBe('"ada"')->and($app->cookies['zitadel-session'])->not->toBe($before);
});

it('keeps the tokens on the server with a session store', function (): void {
    $app = SpecFixture::start(bindings: static function (Application $laravel): void {
        $laravel->singleton(ZitadelUserSessionStoreInterface::class, ZitadelLaravelSessionStore::class);
    });
    $app->visit('/orders');

    $response = $app->get('/orders');

    expect($response->getContent())->toBe('"ada"')->and(strlen($app->cookies['zitadel-session']))->toBeLessThan(200);
});
