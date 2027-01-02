<?php

declare(strict_types=1);

use Zitadel\Auth\Symfony\Spec\Browser;
use Zitadel\Auth\Symfony\Spec\SpecLoginHook;
use Zitadel\Auth\Symfony\Spec\SpecRefusingUsers;

it('leaves no session when the application refuses the user at login', function (): void {
    $browser = Browser::start(['user_factory' => 'spec.users'], ['spec.users' => SpecRefusingUsers::class]);

    $browser->visit('/who');

    expect($browser->holds('zitadel-session'))->toBeFalse()->and($browser->get('/who')->getStatusCode())->toBe(302);
});

it('runs a login hook of the application once for a login', function (): void {
    $browser = Browser::start(services: ['spec.hook' => SpecLoginHook::class]);
    $before = SpecLoginHook::$logins;

    $browser->visit('/who');
    $browser->get('/who');

    expect(SpecLoginHook::$logins - $before)->toBe(1);
});
