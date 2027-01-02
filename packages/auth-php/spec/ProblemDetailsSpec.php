<?php

declare(strict_types=1);

use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Spec\SpecFixture;

it('is a problem document when the API asks for it', function (): void {
    $app = SpecFixture::start();
    $app->protect('/api', $app->auth->resource(new ZitadelResourceUrl(SpecFixture::API), problemDetails: true));

    $response = $app->send('GET', '/api', ['Authorization' => 'Bearer broken']);

    expect($response->getStatusCode())->toBe(401)
        ->and($response->getHeaderLine('Content-Type'))->toBe('application/problem+json')
        ->and($response->getHeaderLine('WWW-Authenticate'))->toContain('Bearer')
        ->and(json_decode((string) $response->getBody(), true))->toBe(['title' => 'token_invalid', 'status' => 401]);
});

it('sends no body without the option', function (): void {
    $app = SpecFixture::start();
    $app->protect('/api', $app->auth->resource(new ZitadelResourceUrl(SpecFixture::API)));

    $response = $app->send('GET', '/api', ['Authorization' => 'Bearer broken']);

    expect((string) $response->getBody())->toBe('');
});
