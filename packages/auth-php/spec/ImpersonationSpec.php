<?php

declare(strict_types=1);

use Zitadel\Auth\Spec\SpecFixture;

/** A route that a support employee must not use for a customer. */
function zitadelOwnOnly(string $issuer): SpecFixture
{
    $app = SpecFixture::start($issuer);
    $guards = $app->auth->guards;
    $app->protect('/password', $guards->all($guards->login(), $guards->noActor()));
    $app->visit('/orders');

    return $app;
}

it('shows both persons in the session', function (): void {
    $app = zitadelOwnOnly('actor');

    $session = $app->session();

    expect([$session->userId->value, $session->actor?->value])->toBe(['ada', 'support']);
});

it('refuses a support employee on a guarded route', function (): void {
    $app = zitadelOwnOnly('actor');

    $response = $app->get('/password');

    expect($response->getStatusCode())->toBe(403);
});

it('lets the person pass there', function (): void {
    $app = zitadelOwnOnly('zitadel');

    $response = $app->get('/password');

    expect($response->getStatusCode())->toBe(200);
});
