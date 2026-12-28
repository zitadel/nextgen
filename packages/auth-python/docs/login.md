# Login

The login uses the authorization code flow with PKCE (RFC 7636). The library checks the state, the nonce and the issuer of the answer (RFC 9207).

## Web applications

The routes serve `/auth/login` and the callback. A login guard sends a user without a session there. You can also start a login in your own handler.

```python
redirect = auth.login.start(
    ZitadelLoginStartOptions(return_to="/orders", prompt=ZitadelPrompt.LOGIN)
)
# Answer 302 with redirect.location and add redirect.cookies.
```

## Command-line tools

The loopback login (RFC 8252) listens on `127.0.0.1` and opens the browser.

```python
tokens = ZitadelLoopbackLogin(auth.login).login(webbrowser.open)
```

## Own rules at login

A `ZitadelLoginHook` sees each new session. Raise `ZitadelAuthError("login_refused")` to refuse it.
