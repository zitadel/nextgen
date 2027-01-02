<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel\Auth;

use Illuminate\Contracts\Auth\Authenticatable;
use Zitadel\Auth\Dialect\ZitadelPrincipal;

/**
 * Maps the caller to the user model of the application, for `Auth::user()`.
 *
 * It runs at login, where a thrown exception refuses the login, and again in every request that
 * asks for the user.
 */
interface ZitadelUserResolverInterface
{
    public function resolve(ZitadelPrincipal $principal): Authenticatable;
}
