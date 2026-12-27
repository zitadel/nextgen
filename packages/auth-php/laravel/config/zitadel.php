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

    // Hosted mode: a project ID without a client ID. The web components log the user in on the
    // login page of the application, and no OIDC setting is read.
    'url' => env('ZITADEL_URL'),
    'project_id' => env('ZITADEL_PROJECT_ID'),
    'project_secret' => env('ZITADEL_PROJECT_SECRET'),
    // The login page of the application, `/login` when unset.
    'login_path' => null,
    // What goes on the login page: `account_name`, `flow_purpose` and `team_id`.
    'sign_in' => [],
    // Read X-Forwarded-Host, -Proto and -For. Only behind a proxy that writes them.
    'trust_forwarded_headers' => false,
    // The time limit of a call to ZITADEL in whole seconds, 5 when unset.
    'proxy_timeout' => null,

    // The cache store that remembers signed messages, so that each is accepted once. All servers
    // must share it, so not `array`. The default store when unset.
    'replay_store' => null,
    'webhook' => [
        // The signing key of a webhook target of ZITADEL.
        'signing_key' => env('ZITADEL_WEBHOOK_KEY'),
        // Accepted age of a call in whole seconds.
        'tolerance' => 300,
    ],
    'mcp' => [
        // Further origins of browser clients of an MCP server, such as `https://app.example.com`.
        'origins' => [],
        // Lists every entry to every caller who can list. It allows no call.
        'visible_to_everyone' => false,
    ],
    // An AuthZEN decision point. Set `endpoint` to '' to find it through the issuer.
    'authzen' => [
        'endpoint' => null,
        // `none` or `openfga`.
        'id_encoding' => 'none',
    ],
    // Named step ups for `zitadel.step_up:<name>`: `['payment' => ['mfa' => true, 'max_age' => 300]]`.
    'assurances' => [],
    // Protected APIs: `['orders' => ['url' => 'https://api.example.com', 'scopes' => ['orders:read']]]`.
    // Also `audiences`, `roles`, `callers`, `proofs` (container names), `remote`, `problem_details`
    // and `token_type`. Guard a route with `ZitadelRequire::api('orders')`.
    'resources' => [],
];
