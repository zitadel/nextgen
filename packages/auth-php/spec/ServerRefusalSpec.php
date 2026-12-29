<?php

declare(strict_types=1);

use Zitadel\Auth\Credential\ZitadelRefreshToken;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Credential\ZitadelSignedCredential;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Grant\ZitadelRefreshGrant;
use Zitadel\Auth\Jose\ZitadelPemSigner;
use Zitadel\Auth\Spec\MockServer;
use Zitadel\Auth\Spec\SpecFixture;

function zitadelRefusal(\Closure $call): ?string
{
    try {
        SpecFixture::watch($call)();
    } catch (ZitadelServerRefusedException $exception) {
        return $exception->serverError;
    }

    return null;
}

it('passes on the error of a refused refresh token', function (): void {
    $app = SpecFixture::start();

    $error = zitadelRefusal(fn() => $app->auth->tokenClient->send(new ZitadelRefreshGrant(new ZitadelRefreshToken('unknown'))));

    expect($error)->toBe('invalid_grant')->and($app->calls('/token'))->toBe(1);
});

it('passes on the refusal of a client that proves nothing', function (): void {
    $app = SpecFixture::start(clientSecret: null);
    $source = $app->auth->serviceTokens();

    $error = zitadelRefusal(fn() => $source->token());

    expect($error)->toBe('invalid_client')->and($app->calls('/token'))->toBe(1);
});

it('sends no second request after a refused code', function (): void {
    $app = SpecFixture::start();
    $callback = (string) preg_replace('/code=[^&]*/', 'code=wrong', $app->callback());

    $response = $app->get($callback);

    expect($response->getStatusCode())->toBe(502)->and($app->calls('/token'))->toBe(1);
});

it('passes on the refusal of a signed client assertion', function (): void {
    $app = SpecFixture::start(
        options: static fn(): array => [
            'credential' => new ZitadelSignedCredential(new ZitadelPemSigner(new ZitadelSecret(MockServer::unknownKey()), 'RS256')),
        ],
        clientSecret: null,
        clientId: 'signed-client',
    );

    $error = zitadelRefusal(fn() => $app->auth->serviceTokens()->token());

    expect($error)->toBe('invalid_client')->and($app->calls('/token'))->toBe(1);
});

it('passes on the refusal of a service account assertion', function (): void {
    $app = SpecFixture::start();
    $signer = new ZitadelPemSigner(new ZitadelSecret(MockServer::clientKey()), 'RS256');

    $error = zitadelRefusal(fn() => $app->auth->tokens->assertion('robot', $signer)->token());

    expect($error)->toBe('invalid_scope')->and($app->calls('/token'))->toBe(1);
});

it('does not log the user in', function (): void {
    $app = SpecFixture::start();
    $callback = (string) preg_replace('/code=[^&]*/', 'code=wrong', $app->callback());

    $response = $app->get($callback);

    expect($response->getStatusCode())->toBeGreaterThanOrEqual(400)->and($app->cookies)->not->toHaveKey('__Host-zitadel-session');
});
