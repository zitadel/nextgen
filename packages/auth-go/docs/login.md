# Login

The login uses the authorization code flow with PKCE (RFC 7636). The library checks the state, the nonce and the issuer of the answer (RFC 9207).

## Web applications

`a.Routes()` serves `/auth/login` and the callback. A login guard sends a user without a session there. You can also start a login in your own handler.

```go
redirect, err := a.Login().Start(ctx, login.ZitadelLoginStartOptions{ReturnTo: "/orders", Prompt: login.PromptLogin()})
if err != nil {
	return err
}
for _, cookie := range redirect.Cookies {
	http.SetCookie(w, cookie)
}
http.Redirect(w, r, redirect.Location.String(), http.StatusFound)
```

## Command-line tools

The loopback login (RFC 8252) listens on `127.0.0.1` and opens the browser.

```go
tokens, err := login.NewLoopbackLogin(a.Login()).Login(ctx, func(address string) error {
	fmt.Println(address)
	return nil
})
```

## Own rules at login

A `login.ZitadelLoginHook` sees each new session. Return `failure.LoginRefused` to refuse it. A hook cannot change the user, the server session or the tokens.
