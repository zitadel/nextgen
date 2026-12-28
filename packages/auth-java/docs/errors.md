# Errors

Every failure is a `ZitadelAuthException`. `code()` gives a `ZitadelErrorCode`, whose `wire()` value and `httpStatus()` are the same in all Zitadel auth libraries.

`assurance_required`, `callback_invalid`, `config_invalid`, `credential_failed`, `issuer_mismatch`, `issuer_not_allowed`, `login_refused`, `login_required`, `permission_missing`, `proof_invalid`, `proof_repeated`, `renewal_refused`, `server_refused`, `server_unavailable`, `session_too_large`, `store_unavailable`, `token_expired`, `token_invalid`, `try_again`, `webhook_invalid`.

`temporary()` says whether a retry can help. `field()` names a wrong setting, `loginUrl()` where to log in, and `serverError()` the OAuth error of the server. No message holds a token or secret.
