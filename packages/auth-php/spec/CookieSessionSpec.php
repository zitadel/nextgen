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

it('renews an expiring token', function (): void {
    $app = SpecFixture::start('short');
    $app->visit('/orders');
    $first = $app->session()->accessToken()->reveal();

    $response = $app->get('/orders');

    expect((string) $response->getBody())->toBe('ada')
        ->and($app->session()->accessToken()->reveal())->not->toBe($first);
});

it('keeps the tokens of a stored session on the server', function (): void {
    $app = SpecFixture::stored();
    $app->visit('/orders');

    $response = $app->get('/orders');

    $session = array_filter($app->cookies, static fn(string $name): bool => !str_contains($name, 'attempt'), ARRAY_FILTER_USE_KEY);
    expect((string) $response->getBody())->toBe('ada')
        ->and($session)->toHaveCount(1)
        ->and(strlen((string) current($session)))->toBeLessThan(200);
});

it('ends after the idle limit', function (): void {
    $app = SpecFixture::start();
    $app->visit('/orders');
    $app->clock->advance(3601);

    $response = $app->get('/orders');

    expect($response->getStatusCode())->toBe(302);
});

it('ends after its maximum life although it was used', function (): void {
    $app = SpecFixture::start();
    $app->visit('/orders');
    $app->clock->advance(3000);
    $app->get('/orders');
    $app->clock->advance(3000);
    $app->get('/orders');
    $app->clock->advance(1300);

    $response = $app->get('/orders');

    expect($response->getStatusCode())->toBe(302)
        ->and($response->getHeaderLine('Set-Cookie'))->toContain('__Host-zitadel-session=; Path=/; Max-Age=0;');
});

it('keeps the cookie away from scripts and other sites', function (): void {
    $app = SpecFixture::start();
    $callback = $app->callback();

    $response = $app->get($callback);

    expect($response->getHeader('Set-Cookie')[0])->toStartWith('__Host-zitadel-session=')
        ->toContain('; Path=/;')->toContain('; HttpOnly; SameSite=Lax; Secure');
});
