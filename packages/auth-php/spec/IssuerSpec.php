<?php

declare(strict_types=1);

use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Spec\SpecFixture;

it('accepts the answer of the server that the login went to', function (): void {
    $app = SpecFixture::start();
    $callback = $app->callback();

    $response = $app->get($callback);

    expect($response->getStatusCode())->toBe(303)->and($callback)->toContain('iss=' . rawurlencode($app->server . '/zitadel'));
});

it('refuses an answer that names another server', function (): void {
    $app = SpecFixture::start();
    $callback = str_replace('iss=' . rawurlencode($app->server . '/zitadel'), 'iss=https%3A%2F%2Fevil.example.com', $app->callback());

    $response = $app->get($callback);

    expect($response->getStatusCode())->toBe(400)->and($app->calls('/token'))->toBe(0);
});

it('refuses an answer without the issuer of a server that sends it', function (): void {
    $app = SpecFixture::start();
    $callback = (string) preg_replace('/iss=[^&]*&?/', '', $app->callback());

    $response = $app->get($callback);

    expect($response->getStatusCode())->toBe(400)->and($app->calls('/token'))->toBe(0);
});

it('is a configuration error when it differs by a trailing slash', function (): void {
    $app = SpecFixture::start('zitadel/');

    expect(fn() => $app->auth->ready())->toThrow(ZitadelConfigInvalidException::class);
});
