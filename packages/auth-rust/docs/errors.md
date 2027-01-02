# Errors

Every call returns `ZitadelAuthError`. `error.code()` gives a code that is equal in all libraries. `code.status()` is the HTTP status. `code.is_temporary()` is true when the same call can work later.

`assurance_required`, `callback_invalid`, `config_invalid`, `credential_failed`, `issuer_mismatch`, `issuer_not_allowed`, `login_refused`, `login_required`, `permission_missing`, `proof_invalid`, `proof_limit_reached`, `proof_repeated`, `renewal_refused`, `server_refused`, `server_unavailable`, `session_too_large`, `store_unavailable`, `token_expired`, `token_invalid`, `try_again`, `webhook_invalid`.

`config_invalid` names the variable or the setting that is wrong. An error never holds a token or a secret.
