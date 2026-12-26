# Errors

Every error of the library is a `*failure.ZitadelAuthError` with a code. Compare codes with `errors.Is`.

```go
if errors.Is(err, auth.ErrLoginRequired) {
	return err
}
```

`Temporary` tells that the same call can work later. `HTTPStatus` gives the status that a guard sends. The file `auth-testdata/vectors/errors.json` lists every code.
