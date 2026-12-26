<?php

declare(strict_types=1);

use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Login\ZitadelLoginStartOptions;
use Zitadel\Auth\Spec\SpecFixture;

it('asks the login server for the team and the known account', function (): void {
    $app = SpecFixture::start();

    $redirect = $app->auth->login->start(new ZitadelLoginStartOptions(team: new ZitadelTeamId('acme'), loginHint: 'ada@acme.example.com'));

    expect(rawurldecode($redirect->location->toString()))->toContain('urn:zitadel:iam:org:id:acme')
        ->toContain('login_hint=ada@acme.example.com');
});

it('asks for no team when none is named', function (): void {
    $app = SpecFixture::start();

    $redirect = $app->auth->login->start();

    expect(rawurldecode($redirect->location->toString()))->not->toContain('urn:zitadel:iam:org:id:');
});

it('makes the team of the user the active team', function (): void {
    $app = SpecFixture::start();

    $app->visit('/orders');

    expect($app->session()->team?->value)->toBe('acme');
});
