# Login

`auth.routes()` serves `/auth/login`, the callback and logout. The login is the authorization code flow with PKCE. The library also checks the issuer of the answer (RFC 9207).

`/auth/login?return_to=/orders&team=acme` returns to `/orders` and asks for the team `acme`. The library refuses an answer for another team. `return_to` must be a path of the application. `?resource=https://api.example.com` asks for a token of that API (RFC 8707).

## Start a login in your own handler

```swift
let redirect = try await auth.login.start(ZitadelLoginStartOptions(returnTo: "/orders"), request: request)
return redirect.response
```

The answer holds a cookie, so send the whole response. `auth.login.finish(request)` handles the callback.

## Run own rules after a login

```swift
struct Blocked: ZitadelLoginHook {
    func afterLogin(_ session: ZitadelUserSession) async throws -> ZitadelUserSession {
        if session.userId.value.hasPrefix("blocked-") { throw ZitadelAuthError(.loginRefused) }
        return session
    }
}

let auth = try ZitadelAuth(ZitadelAuthConfig.fromEnv(), options: ZitadelAuthOptions(loginHooks: [Blocked()]))
```

More parameters for the authorization request are `ZitadelAuthorizeStep`s in `ZitadelAuthOptions`. An own step cannot replace `response_type`, `client_id`, `redirect_uri`, `scope`, `request`, `state`, `nonce` or the PKCE values. Give more scopes in the configuration or in the start options.

## Log in from a command-line tool

The tool opens the browser and waits for the answer on a local port of `127.0.0.1` (RFC 8252). It fails with `try_again` after five minutes. The configuration needs no redirect URL and no secret.

```swift
let tokens = try await ZitadelLoopbackLogin(auth.login).login { address in
    print("Open \(address)")
}
print(tokens.expiresAt as Any)
```
