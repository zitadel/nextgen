# Tokens

A program that calls an API gets tokens from a token source. The source keeps a token until it expires.

```python
secret = ZitadelSecret(os.environ["JOB_CLIENT_SECRET"])
source = auth.tokens.service(credential=ZitadelSecretCredential("job", secret))
token = source.token()
```

A service can also sign with its key, through `ZitadelSignedCredential`.

A web application gets a token for a second API from the session.

```python
session = auth.tokens.access_token_for(session, "https://payroll.example.com")
```
