<?php

declare(strict_types=1);

use Zitadel\Auth\Spec\SpecFixture;

it('knows the user on the next request without a call to the server', function (): void {
    $app = SpecFixture::start();
    $app->visit('/orders');
    $calls = count($app->transport->requests);

    $response = $app->get('/orders');

    expect((string) $response->getBody())->toBe('ada')->and($app->transport->requests)->toHaveCount($calls);
});

it('refuses a cookie that was changed', function (): void {
    $app = SpecFixture::start();
    $app->visit('/orders');
    $app->cookies['__Host-zitadel-session'] = substr($app->cookies['__Host-zitadel-session'], 0, -4) . 'AAAA';

    $response = $app->get('/orders');

    expect($response->getStatusCode())->toBe(302);
});

it('ends the session after the idle limit', function (): void {
    $app = SpecFixture::start();
    $app->visit('/orders');
    $app->clock->advance(3601);

    $response = $app->get('/orders');

    expect($response->getStatusCode())->toBe(302);
});

it('ends the session after its maximum life although it was used', function (): void {
    $app = SpecFixture::start();
    $app->visit('/orders');
    $app->clock->advance(3000);
    $app->get('/orders');
    $app->clock->advance(3000);
    $app->get('/orders');
    $app->clock->advance(1300);

    $response = $app->get('/orders');

    expect($response->getStatusCode())->toBe(302);
});

it('keeps the cookie away from scripts and other sites', function (): void {
    $app = SpecFixture::start();
    $callback = $app->callback();

    $response = $app->get($callback);

    expect($response->getHeader('Set-Cookie')[0])->toStartWith('__Host-zitadel-session=')
        ->toContain('; Path=/;')->toContain('; HttpOnly; Secure; SameSite=Lax');
});
