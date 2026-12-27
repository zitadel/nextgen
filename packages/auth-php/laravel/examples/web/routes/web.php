<?php

declare(strict_types=1);

use Illuminate\Support\Facades\Auth;
use Illuminate\Support\Facades\Route;
use Zitadel\Auth\Laravel\Http\Middleware\ZitadelRequire;

// The package adds /auth/login, /auth/callback and /auth/logout.
Route::get('/', static fn(): string => '<p><a href="/auth/login?return_to=/profile">Log in</a></p>');

Route::get('/profile', static function (): string {
    $id = Auth::id();

    // Logout changes state, so it is a form with a CSRF token and not a link.
    return '<p>User ' . e(is_string($id) ? $id : '') . '</p>'
        . '<form method="post" action="/auth/logout">'
        . '<input type="hidden" name="_token" value="' . e(csrf_token()) . '">'
        . '<button>Log out</button></form>';
})->middleware(ZitadelRequire::login());
