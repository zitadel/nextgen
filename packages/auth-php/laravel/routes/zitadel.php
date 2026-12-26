<?php

declare(strict_types=1);

use Illuminate\Support\Facades\Config;
use Illuminate\Support\Facades\Route;
use Zitadel\Auth\Laravel\Http\Controllers\ZitadelRouteController;
use Zitadel\Auth\Laravel\ZitadelServiceProvider;
use Zitadel\Auth\Middleware\ZitadelRouteHandler;
use Zitadel\Auth\Proxy\ZitadelHostedProxy;

// Routes of the browser. A logout form needs `@csrf`, like every Laravel form.
Route::middleware('web')->group(static function (): void {
    Route::any(ZitadelRouteHandler::LOGIN, ZitadelRouteController::class)->name('zitadel.login');
    Route::any(ZitadelServiceProvider::callbackPath(Config::get('zitadel.redirect_url')), ZitadelRouteController::class)
        ->name('zitadel.callback');
    Route::any(ZitadelRouteHandler::LOGOUT, ZitadelRouteController::class)->name('zitadel.logout');
    Route::any(ZitadelRouteHandler::LOGOUT_RETURN, ZitadelRouteController::class)->name('zitadel.logout.callback');
});

// Calls of servers and of the web components. They carry their own proof, so no CSRF check
// and no Laravel session runs for them.
Route::any(ZitadelRouteHandler::BACK_CHANNEL, ZitadelRouteController::class)->name('zitadel.backchannel-logout');
Route::any(ZitadelHostedProxy::PATH . '/{path}', ZitadelRouteController::class)->where('path', '.*')->name('zitadel.proxy');
