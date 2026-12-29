<?php

declare(strict_types=1);

use Zitadel\Auth\ZitadelAuth;

it('loads through the autoloader', function (): void {
    expect(class_exists(ZitadelAuth::class))->toBeTrue();
});
