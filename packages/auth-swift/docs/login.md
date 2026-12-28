# Login

`auth.routes()` serves `/auth/login`, the callback and logout with the authorization code flow and PKCE. To start a login in your own handler, use `auth.login.start` and set the cookies of the answer; `auth.login.finish(request)` handles the callback. A command-line tool can use the loopback login. Checks after a login are `ZitadelLoginHook`s; more parameters are `ZitadelAuthorizeStep`s in `ZitadelAuthOptions`. An own step cannot replace `state`, `nonce` or the PKCE values.
