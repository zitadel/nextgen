# Errors

Errors are `ZitadelAuthError` with `code`, `httpStatus` and `temporary`. The codes and statuses are those of `auth-testdata/vectors/errors.json`. The description has no secrets and not the text of the server. A temporary error means that the same call can work later; guards answer it with 503 and `retry-after: 5`. `ZitadelProblem` writes an RFC 9457 answer.
