<?php

declare(strict_types=1);

use Zitadel\Auth\Authzen\ZitadelAuthZenDecider;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelTeamId;
use Zitadel\Auth\Permission\ZitadelAction;
use Zitadel\Auth\Permission\ZitadelObjectRef;
use Zitadel\Auth\Spec\SpecFixture;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

/** @return array{SpecFixture, ZitadelAuth, ZitadelPrincipal} an application that asks the decision point */
function zitadelDecisions(): array
{
    $app = SpecFixture::start();
    $app->visit('/orders');
    $principal = $app->session()->principal($app->auth->options->dialect);
    $decider = new ZitadelAuthZenDecider($app->auth, $app->server . '/zitadel');
    $auth = new ZitadelAuth($app->auth->config, $app->http, $app->cache, new ZitadelAuthOptions(clock: $app->clock, decider: $decider, logger: $app->logger));

    return [$app, $auth, $principal];
}

it('answers a user with the role %s with %i', function (string $role, int $status): void {
    $app = SpecFixture::start();
    $app->visit('/orders');
    $app->protect('/orders', $app->auth->guards->role(new ZitadelRole($role)));

    $response = $app->get('/orders');

    expect($response->getStatusCode())->toBe($status);
})->with([['admin', 200], ['owner', 403]]);

it('answers a role question without a call', function (): void {
    [$app, $auth, $principal] = zitadelDecisions();
    $calls = count($app->transport->requests);

    $answer = $auth->decide($principal, new ZitadelRole('admin'), new ZitadelTeamId('acme'));

    expect($answer->allowed)->toBeTrue()->and($app->transport->requests)->toHaveCount($calls);
});

it('allows what the decision point allows', function (): void {
    [, $auth, $principal] = zitadelDecisions();

    $answer = $auth->decide($principal, new ZitadelAction('read'), object: new ZitadelObjectRef('document', '42'));

    expect($answer->allowed)->toBeTrue();
});

it('refuses what the decision point refuses', function (): void {
    [, $auth, $principal] = zitadelDecisions();

    $answer = $auth->decide($principal, new ZitadelAction('delete'), object: new ZitadelObjectRef('document', '42'));

    expect($answer->allowed)->toBeFalse();
});

it('answers many objects in the order asked', function (): void {
    [, $auth, $principal] = zitadelDecisions();

    $answers = $auth->decideAll($principal, new ZitadelAction('read'), [new ZitadelObjectRef('document', '1'), new ZitadelObjectRef('document', '42')]);

    expect(array_column($answers, 'allowed'))->toBe([false, true]);
});

it('allows nothing', function (): void {
    [$app, $auth, $principal] = zitadelDecisions();
    $app->transport->failNext(1);

    expect(SpecFixture::watch(fn() => $auth->can($principal, new ZitadelAction('read'), object: new ZitadelObjectRef('document', '42'))))
        ->toThrow(ZitadelServerUnavailableException::class);
});

it('refuses an action without a decision point', function (): void {
    $app = SpecFixture::start();

    expect(fn() => $app->auth->guards->can(new ZitadelAction('refund')))->toThrow(ZitadelConfigInvalidException::class);
});
