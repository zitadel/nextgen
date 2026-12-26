<?php

declare(strict_types=1);

/*
 * The settings of the Zitadel auth library. They hold scalar values only, so
 * `config:cache` works. They are checked on first use and by `zitadel:check`.
 */
return [
    // The address of the ZITADEL instance.
    'issuer' => env('ZITADEL_ISSUER'),
    'client_id' => env('ZITADEL_CLIENT_ID'),
    // Leave unset for a public client.
    'client_secret' => env('ZITADEL_CLIENT_SECRET'),
    // Scopes of every login, with spaces between them. `offline_access` when empty.
    'scopes' => '',
    // The page after login and logout.
    'default_return_to' => '/',
    // Accepted clock difference in whole seconds; 60 when unset.
    'leeway' => null,

    // Web login. Set all four, or none of them for an application that only protects an API.
    'redirect_url' => env('ZITADEL_REDIRECT_URL'),
    // At least 32 bytes. Separate several with a comma: the first encrypts, every one decrypts.
    'secret' => env('ZITADEL_SECRET'),
    // Whole seconds.
    'session_idle' => env('ZITADEL_SESSION_IDLE'),
    'session_max' => env('ZITADEL_SESSION_MAX'),
];
