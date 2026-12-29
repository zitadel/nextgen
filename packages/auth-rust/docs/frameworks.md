# Frameworks

`zitadel-auth` works with every `tower` server. Two frameworks have an adapter of their own, and a test proves each one: `zitadel-auth-axum` in `axum/` for axum, which the specs under `tests/spec` use, and `zitadel-auth-actix` in `actix/` for Actix Web, which has its own tests under `actix/tests/it`.

Use the adapter of your framework when it has one. Any other framework can call the `tower` layers and services of `ZitadelAuth` directly, as the guide in [login](login.md) shows.
