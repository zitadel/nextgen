<?php

declare(strict_types=1);

use Zitadel\Auth\Failure\ZitadelLoginRequiredException;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Spec\SpecFixture;

it('keeps the session for its own team', function (): void {
    $app = SpecFixture::start();
    $app->visit('/orders');
    $session = $app->session();

    $next = $app->auth->sessions->switchTeam($session, new ZitadelTeamId('acme'));

    expect($next->team?->value)->toBe('acme');
});

it('needs a new login for another team', function (): void {
    $app = SpecFixture::start();
    $app->visit('/orders');
    $session = $app->session();

    expect(SpecFixture::watch(fn() => $app->auth->sessions->switchTeam($session, new ZitadelTeamId('beta'))))
        ->toThrow(ZitadelLoginRequiredException::class);
});

it('names the address of the login for the other team', function (): void {
    $app = SpecFixture::start();
    $app->visit('/orders');
    $address = null;

    try {
        SpecFixture::watch(fn() => $app->auth->sessions->switchTeam($app->session(), new ZitadelTeamId('beta')))();
    } catch (ZitadelLoginRequiredException $exception) {
        $address = $exception->loginUrl;
    }

    expect($address)->not->toBeNull();
});
