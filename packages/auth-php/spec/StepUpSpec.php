<?php

declare(strict_types=1);

use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\Failure\ZitadelAssuranceRequiredException;
use Zitadel\Auth\Login\ZitadelLoginStartOptions;
use Zitadel\Auth\Spec\SpecFixture;

function zitadelStrongRoute(string $issuer, ZitadelAssurance $assurance): SpecFixture
{
    $app = SpecFixture::start($issuer);
    $guards = $app->auth->guards;
    $app->protect('/transfer', $guards->all($guards->login(), $guards->stepUp($assurance)));
    $app->visit('/orders');

    return $app;
}

it('lets a login with two factors pass', function (): void {
    $app = zitadelStrongRoute('mfa', new ZitadelAssurance(mfa: true));

    $response = $app->get('/transfer');

    expect($response->getStatusCode())->toBe(200);
});

it('lets a fresh enough login in', function (): void {
    $app = SpecFixture::start('zitadel');
    $app->protect('/transfer', $app->auth->guards->stepUp(new ZitadelAssurance(maxAge: new \DateInterval('PT10M'))));

    $response = $app->visit('/transfer');

    expect($response->getStatusCode())->toBe(200);
});

it('asks an API caller for a stronger login', function (): void {
    $app = zitadelStrongRoute('zitadel', new ZitadelAssurance(mfa: true));

    $response = $app->send('POST', '/transfer');

    expect($response->getHeaderLine('WWW-Authenticate'))->toBe('Bearer error="insufficient_user_authentication", acr_values="mfa"');
});

it('asks for a newer login', function (): void {
    $app = zitadelStrongRoute('old', new ZitadelAssurance(maxAge: new \DateInterval('PT5M')));

    $response = $app->send('POST', '/transfer');

    expect($response->getHeaderLine('WWW-Authenticate'))->toBe('Bearer error="insufficient_user_authentication", max_age=300');
});

it('sends a browser with a weak login to a new login', function (): void {
    $app = zitadelStrongRoute('zitadel', new ZitadelAssurance(mfa: true));

    $response = $app->get('/transfer');

    expect($response->getHeaderLine('Location'))->toContain('acr_values=mfa');
});

it('sends a login that is too old to the login page', function (): void {
    $app = zitadelStrongRoute('old', new ZitadelAssurance(maxAge: new \DateInterval('PT5M')));

    $response = $app->get('/transfer');

    expect($response->getHeaderLine('Location'))->toContain('max_age=300');
});

it('asks the login server for the strength', function (): void {
    $app = SpecFixture::start();

    $redirect = $app->auth->login->start(new ZitadelLoginStartOptions(assurance: new ZitadelAssurance(mfa: true, maxAge: new \DateInterval('PT5M'))));

    expect($redirect->location->toString())->toContain('acr_values=mfa')->toContain('max_age=300');
});

it('refuses a password login where two factors are asked', function (): void {
    $app = SpecFixture::start();
    $redirect = $app->auth->login->start(new ZitadelLoginStartOptions(assurance: new ZitadelAssurance(mfa: true)));
    $callback = SpecFixture::follow($redirect->location->toString());
    $app->cookies['__Host-zitadel-attempt'] = $redirect->cookies[0]->value;

    expect(SpecFixture::watch(fn() => $app->auth->login->finish($app->request('GET', $callback))))->toThrow(ZitadelAssuranceRequiredException::class);
});
