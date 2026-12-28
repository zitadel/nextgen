# Getting started

This library adds ZITADEL login and token checks to a Python program. It needs Python 3.11 or later.

```sh
pip install zitadel-auth            # or zitadel-auth[fastapi], [django], [flask], [mcp]
```

Set the issuer, the client ID and the other values in the environment. The file `examples/.env.example` lists the names.

## Build the object

`ZitadelAuth` checks the settings and does no network call.

```python
config = ZitadelAuthConfig.from_env(os.environ)
auth = ZitadelAuth(config)
```

Then add the routes and protect a page. In FastAPI or Starlette:

```python
install(app, auth)


@app.get("/orders")
async def orders(context=Depends(require(auth.guards.login()))):
    return {"user": context.session.user_id}
```

For WSGI use `ZitadelWsgi(auth, app)` and `guarded(guard, app)`. Django has its own module in `zitadel_auth.integrations.django`.

ZITADEL v4 and the next version of ZITADEL both work. Use `ZitadelAuthOptions(dialect=ZitadelV5Dialect())` for the next version.
