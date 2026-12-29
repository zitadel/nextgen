<?php

declare(strict_types=1);

use Zitadel\Auth\Dialect\ZitadelV5Dialect;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Login\ZitadelLoginStartOptions;
use Zitadel\Auth\Spec\SpecFixture;
use Zitadel\Auth\Spec\SpecParts;

function zitadelAudienceOf(string $token): mixed
{
    $claims = json_decode((string) base64_decode(strtr(explode('.', $token)[1], '-_', '+/'), true), true);

    return is_array($claims) ? $claims['aud'] ?? null : null;
}

it('names the API in the login', function (): void {
    $app = SpecFixture::start('plain');

    $redirect = $app->auth->login->start(new ZitadelLoginStartOptions(resources: [new ZitadelResourceUrl(SpecFixture::API)]));

    expect(rawurldecode($redirect->location->toString()))->toContain('resource=' . SpecFixture::API);
});

it('is added to the session', function (): void {
    $app = SpecFixture::start('plain');
    $api = new ZitadelResourceUrl(SpecFixture::API);
    $app->logInFor($api);

    $session = $app->auth->tokens->accessTokenFor($app->session(), $api);

    expect(zitadelAudienceOf($session->accessTokenFor($api)->reveal()))->toBe(SpecFixture::API);
});

it('is refused for an API that the login did not ask for', function (): void {
    $app = SpecFixture::start();
    $app->visit('/orders');
    $api = new ZitadelResourceUrl(SpecFixture::API);

    expect(SpecFixture::watch(fn() => $app->auth->tokens->accessTokenFor($app->session(), $api)))
        ->toThrow(ZitadelConfigInvalidException::class);
});

it('is refused when the new token does not name the API', function (): void {
    $app = SpecFixture::start('zitadel', static fn(SpecParts $p): array => ['dialect' => new ZitadelV5Dialect()]);
    $other = new ZitadelResourceUrl('https://payroll.example.com');
    $app->logInFor($other);

    expect(SpecFixture::watch(fn() => $app->auth->tokens->accessTokenFor($app->session(), $other)))
        ->toThrow(ZitadelTokenInvalidException::class);
});

it('asks once while the token of the API lasts', function (): void {
    $app = SpecFixture::start('plain');
    $api = new ZitadelResourceUrl(SpecFixture::API);
    $app->logInFor($api);
    $session = $app->auth->tokens->accessTokenFor($app->session(), $api);

    $app->auth->tokens->accessTokenFor($session, $api);

    expect($app->calls('/token'))->toBe(2);
});
