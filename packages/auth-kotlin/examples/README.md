# Examples

Each example is its own Gradle project of this build, with a README that says how to run it. There are four programs: the `web` example (port 3000) runs a server-rendered login and logout flow, the `api` example (port 3001) checks access tokens on a REST API, the `mcp` example (port 3002) runs a Model Context Protocol server, and the `hosted` example (port 3000) uses the hosted login of the next version of ZITADEL.

Every example uses the `auth` library from `core/`, so the names of its settings come from `ZitadelAuthConfig.fromEnv`. Put the values in a `.env` file next to the example you run; `.env` is never committed.

The examples use the library's default dialect, which is ZITADEL v5 (Nextgen). To run one against ZITADEL v4.2.0 (tested), pass the V4 dialect in the program when you build the instance:

```kotlin
val auth = ZitadelAuth(ZitadelAuthConfig.fromEnv(System.getenv()), ZitadelAuthOptions.builder().dialect(ZitadelV4Dialect()).build())
```

The classes are `com.zitadel.auth.auth.ZitadelAuthOptions` and `com.zitadel.auth.dialect.ZitadelV4Dialect`.
