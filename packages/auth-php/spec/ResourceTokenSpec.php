<?php

declare(strict_types=1);

use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Login\ZitadelLoginStartOptions;
use Zitadel\Auth\Spec\SpecFixture;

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

it('gets a token for one API from the session', function (): void {
    $app = SpecFixture::start('plain');
    $api = new ZitadelResourceUrl(SpecFixture::API);
    $app->logInFor($api);

    $session = $app->auth->tokens->accessTokenFor($app->session(), $api);

    expect(zitadelAudienceOf($session->accessTokenFor($api)->reveal()))->toBe(SpecFixture::API);
});

it('asks once while the token of the API lasts', function (): void {
    $app = SpecFixture::start('plain');
    $api = new ZitadelResourceUrl(SpecFixture::API);
    $app->logInFor($api);
    $session = $app->auth->tokens->accessTokenFor($app->session(), $api);

    $app->auth->tokens->accessTokenFor($session, $api);

    expect($app->calls('/token'))->toBe(2);
});
