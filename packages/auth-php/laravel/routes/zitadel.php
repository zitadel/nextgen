<?php

declare(strict_types=1);

use Illuminate\Support\Facades\Config;
use Illuminate\Support\Facades\Route;
use Zitadel\Auth\Laravel\Http\Controllers\ZitadelRouteController;
use Zitadel\Auth\Laravel\ZitadelServiceProvider;
use Zitadel\Auth\Proxy\ZitadelHostedProxy;

// Routes of the browser. A logout form needs `@csrf`, like every Laravel form.
Route::middleware('web')->group(static function (): void {
    Route::any(ZitadelServiceProvider::routePath(Config::get('zitadel.redirect_url'), 'login'), ZitadelRouteController::class)->name('zitadel.login');
    Route::any(ZitadelServiceProvider::callbackPath(Config::get('zitadel.redirect_url')), ZitadelRouteController::class)
        ->name('zitadel.callback');
    Route::any(ZitadelServiceProvider::routePath(Config::get('zitadel.redirect_url'), 'logout'), ZitadelRouteController::class)->name('zitadel.logout');
    Route::any(ZitadelServiceProvider::routePath(Config::get('zitadel.redirect_url'), 'logout/callback'), ZitadelRouteController::class)->name('zitadel.logout.callback');
});

// The protected resource metadata (RFC 9728) of the APIs in `zitadel.resources`.
if (Config::get('zitadel.resources') !== [] && Config::get('zitadel.resources') !== null) {
    Route::get('/.well-known/oauth-protected-resource/{path?}', ZitadelRouteController::class)
        ->where('path', '.*')->name('zitadel.resource-metadata');
}

// Calls of servers and of the web components. They carry their own proof, so no CSRF check
// and no Laravel session runs for them.
Route::any(ZitadelServiceProvider::routePath(Config::get('zitadel.redirect_url'), 'backchannel-logout'), ZitadelRouteController::class)->name('zitadel.backchannel-logout');
Route::any(ZitadelHostedProxy::PATH . '/{path}', ZitadelRouteController::class)->where('path', '.*')->name('zitadel.proxy');
Route::any(ZitadelHostedProxy::WELL_KNOWN_PATH . '{project}', ZitadelRouteController::class)->name('zitadel.proxy.metadata');
