# Frameworks

The library runs in the Python web frameworks through the adapters in `zitadel_auth.integrations`. The table lists each adapter and whether a test of this repository runs it.

| Framework | Module in `zitadel_auth.integrations` | Tested |
| --- | --- | --- |
| FastAPI | `fastapi`: `install(app, auth)`, `Depends(require(guard))` | Yes |
| Starlette | `starlette`: the same two functions | Through FastAPI |
| Flask | `flask`: `install(app, auth)`, `@require(guard)`, caller in `flask.g.zitadel` | Yes |
| Django | `django`: `ZitadelDjangoMiddleware` with `settings.ZITADEL_AUTH`, `@require(guard)` | `require` only, not the middleware |
| Any ASGI server | `asgi`: `ZitadelAsgiMiddleware(app, auth)` | Through FastAPI |
| Any WSGI server | `wsgi`: `ZitadelWsgi(auth, app)`, `guarded(guard, app)` | Through Flask |

"Tested" means that a test of this repository runs the framework. "Compiled only" means that the adapter is built but no test runs it.
