<?php

declare(strict_types=1);

use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Permission\ZitadelAction;
use Zitadel\Auth\Spec\SpecFixture;

it('answers a user with the role %s with %i', function (string $role, int $status): void {
    $app = SpecFixture::start();
    $app->visit('/orders');
    $app->protect('/orders', $app->auth->guards->role(new ZitadelRole($role)));

    $response = $app->get('/orders');

    expect($response->getStatusCode())->toBe($status);
})->with([['admin', 200], ['owner', 403]]);

it('refuses an action without a decision point', function (): void {
    $app = SpecFixture::start();

    expect(fn() => $app->auth->guards->can(new ZitadelAction('refund')))->toThrow(ZitadelConfigInvalidException::class);
});
