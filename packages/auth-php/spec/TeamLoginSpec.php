<?php

declare(strict_types=1);

use Zitadel\Auth\Failure\ZitadelLoginRefusedException;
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

it('is refused when the server answers for another team', function (): void {
    $app = SpecFixture::start();
    $redirect = $app->auth->login->start(new ZitadelLoginStartOptions(team: new ZitadelTeamId('other')));
    $callback = SpecFixture::follow($redirect->location->toString());
    $app->cookies['__Host-zitadel-attempt'] = $redirect->cookies[0]->value;

    expect(SpecFixture::watch(fn() => $app->auth->login->finish($app->request('GET', $callback))))->toThrow(ZitadelLoginRefusedException::class);
});

it('gives a session of that team', function (): void {
    $app = SpecFixture::start();

    $app->visit('/orders');

    expect($app->session()->team?->value)->toBe('acme')->and((string) $app->get('/orders')->getBody())->toBe('ada');
});
