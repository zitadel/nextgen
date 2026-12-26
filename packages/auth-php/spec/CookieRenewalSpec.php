<?php

declare(strict_types=1);

use Zitadel\Auth\Spec\SpecFixture;

it('sends the renewed cookie with the answer that renewed', function (): void {
    $app = SpecFixture::start('short');
    $app->visit('/orders');
    $old = $app->cookies['__Host-zitadel-session'];

    $app->get('/orders');

    expect($app->cookies['__Host-zitadel-session'])->not->toBe($old);
});

it('keeps the user logged in across the expiry of the access token', function (): void {
    $app = SpecFixture::start('short');
    $app->visit('/orders');
    $app->get('/orders');
    $app->clock->advance(25);

    $response = $app->get('/orders');

    expect((string) $response->getBody())->toBe('ada');
});
