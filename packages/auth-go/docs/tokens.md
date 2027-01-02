# Tokens

A program that calls an API gets tokens from a token source. The source keeps a token until it expires.

```go
secret, err := credential.NewSecret(os.Getenv("JOB_CLIENT_SECRET"))
if err != nil {
	return err
}
job, err := credential.NewSecretCredential("job", secret)
if err != nil {
	return err
}
source, err := a.Tokens().Service(job)
if err != nil {
	return err
}
client := token.Client(source)
```

A service can also sign with its key, through `credential.NewSignedCredential`. The client sends the token to one origin only.

A web application gets a token for a second API from the session.

```go
s, _ := session.From(r.Context())
s, err := a.Tokens().AccessTokenFor(r.Context(), s, "https://payroll.example.com")
```

## Revoke a token

`a.Tokens().Revoke(ctx, token)` cancels an access or refresh token (RFC 7009). The token sources give it no more, and the service token is removed from the cache.
