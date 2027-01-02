<?php

declare(strict_types=1);

use Illuminate\Foundation\Application;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\Config;

require __DIR__ . '/../vendor/autoload.php';

// Laravel writes sessions, views and its caches. They go to the temporary folder.
$storage = sys_get_temp_dir() . '/zitadel-example-laravel';
foreach (['/bootstrap/cache', '/framework/cache/data', '/framework/sessions', '/framework/views', '/logs'] as $folder) {
    if (!is_dir($storage . $folder)) {
        mkdir($storage . $folder, 0o700, true);
    }
}

$app = Application::configure(basePath: dirname(__DIR__))
    ->withRouting(web: __DIR__ . '/../routes/web.php')
    ->withMiddleware()
    ->withExceptions()
    ->create();
$app->useStoragePath($storage);
$app->useBootstrapPath($storage . '/bootstrap');
// The defaults of Laravel want a database. The library needs a cache with locks, such as files.
$app->booting(static function (): void {
    Config::set(['cache.default' => 'file', 'session.driver' => 'file']);
});

$app->handleRequest(Request::capture());
