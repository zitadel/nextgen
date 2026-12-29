<?php

declare(strict_types=1);

use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Spec\SpecFixture;

it('gets a token without a user', function (): void {
    $app = SpecFixture::start();

    $token = $app->auth->serviceTokens([new ZitadelScope('jobs')], new ZitadelResourceUrl(SpecFixture::API))->token();

    expect($token->reveal())->toStartWith('eyJ')
        ->and($app->lastForm('/token'))->toMatchArray(['grant_type' => 'client_credentials', 'scope' => 'jobs', 'resource' => SpecFixture::API]);
});

it('revokes a token without a user', function (): void {
    $app = SpecFixture::start();
    $token = $app->auth->serviceTokens([new ZitadelScope('jobs')], new ZitadelResourceUrl(SpecFixture::API))->token();

    expect(fn() => $app->auth->tokens->revoke($token))->not->toThrow(\Throwable::class);
});

it('reuses the token while it lasts', function (): void {
    $app = SpecFixture::start();
    $source = $app->auth->serviceTokens();
    $source->token();

    $source->token();

    expect($app->calls('/token'))->toBe(1);
});

it('shares the sealed token with the next request', function (): void {
    $app = SpecFixture::start();
    $app->auth->serviceTokens()->token();

    $app->auth->serviceTokens()->token();

    expect($app->calls('/token'))->toBe(1);
});

it('gets a new token before the old one expires', function (): void {
    $app = SpecFixture::start();
    $source = $app->auth->serviceTokens();
    $source->token();
    $app->clock->advance(3590);

    $source->token();

    expect($app->calls('/token'))->toBe(2);
});

it('fails when the token server cannot be reached', function (): void {
    $app = SpecFixture::start();
    $app->auth->metadata();
    $app->transport->failNext(1);

    expect(SpecFixture::watch(fn() => $app->auth->serviceTokens()->token()))->toThrow(ZitadelServerUnavailableException::class);
});
