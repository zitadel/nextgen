<?php

declare(strict_types=1);

use Zitadel\Auth\Spec\SpecFixture;

it('keeps the tokens on the server', function (): void {
    $app = SpecFixture::stored();

    $app->visit('/orders');

    expect(strlen($app->cookies['__Host-zitadel-session']))->toBeLessThan(200);
});

it('knows the user on the next request', function (): void {
    $app = SpecFixture::stored();
    $app->visit('/orders');

    $response = $app->get('/orders');

    expect((string) $response->getBody())->toBe('ada');
});

it('is gone after logout even with the old cookie', function (): void {
    $app = SpecFixture::stored();
    $app->visit('/orders');
    $cookies = $app->cookies;
    $app->send('POST', '/auth/logout');
    $app->cookies = $cookies;

    $response = $app->get('/orders');

    expect($response->getStatusCode())->toBe(302);
});

it('forgets a session that the store no longer holds', function (): void {
    $store = new \Zitadel\Auth\Session\ZitadelMemoryStore();
    $app = SpecFixture::stored(store: $store);
    $app->visit('/orders');
    $store->delete($app->session()->id);

    $response = $app->get('/orders');

    expect($response->getStatusCode())->toBe(302);
});
