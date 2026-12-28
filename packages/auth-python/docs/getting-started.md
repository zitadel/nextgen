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

## Supported frameworks

| Framework | Module in `zitadel_auth.integrations` | Tested |
| --- | --- | --- |
| FastAPI | `fastapi`: `install(app, auth)`, `Depends(require(guard))` | Yes |
| Starlette | `starlette`: the same two functions | Through FastAPI |
| Flask | `flask`: `install(app, auth)`, `@require(guard)`, caller in `flask.g.zitadel` | Yes |
| Django | `django`: `ZitadelDjangoMiddleware` with `settings.ZITADEL_AUTH`, `@require(guard)` | `require` only, not the middleware |
| Any ASGI server | `asgi`: `ZitadelAsgiMiddleware(app, auth)` | Through FastAPI |
| Any WSGI server | `wsgi`: `ZitadelWsgi(auth, app)`, `guarded(guard, app)` | Through Flask |

"Tested" means that a test of this repository runs the framework. "Compiled only" means that the adapter is built but no test runs it.
