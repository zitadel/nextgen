<?php

declare(strict_types=1);

use Zitadel\Auth\ZitadelAuth;

it('loads through require()', function (): void {
    expect(class_exists(ZitadelAuth::class))->toBeTrue();
});

it('needs no helper of a bundler', function (): void {
    $code = '';
    foreach (new RecursiveIteratorIterator(new RecursiveDirectoryIterator(dirname(__DIR__) . '/src')) as $file) {
        if ($file instanceof SplFileInfo && $file->getExtension() === 'php') {
            $code .= file_get_contents($file->getPathname());
        }
    }

    expect($code)->not->toMatch('/["\']tslib["\']|_usingCtx|__privateAdd/');
});
