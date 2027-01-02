# Hosted example

A web application with the hosted login: the web components of Zitadel on your own page, with no OIDC client. The login page is at `/login`. The home page greets the user of the session.

You need a Zitadel server of the next version and a project on it. The mock server of the web example does not work here. The login page loads the web component from a CDN.

Copy `.env.example` to `.env` and set the values. Then run:

```sh
make serve
```

Open <http://localhost:3000>.

## Use ZITADEL v4

The examples use the library's default dialect, which is ZITADEL v5 (Nextgen). To use ZITADEL v4.2.0 (tested), pass the V4 dialect in the program when you build the instance:

```kotlin
val auth = ZitadelAuth(ZitadelAuthConfig.fromEnv(System.getenv()), ZitadelAuthOptions.builder().dialect(ZitadelV4Dialect()).build())
```

The classes are `com.zitadel.auth.auth.ZitadelAuthOptions` and `com.zitadel.auth.dialect.ZitadelV4Dialect`.
