# Hosted example

A web application with the hosted login: the web components of Zitadel on your own page, with no OIDC client. The login page is at `/login`. The home page greets the user of the session.

You need a Zitadel server of the next version and a project on it. The mock server of the other examples does not work here. The login page loads the web component from a CDN.

Copy `.env.example` to `.env` and set the values. Then run:

```sh
make serve
```

Open <http://localhost:3000>.

## Use ZITADEL v4

The examples follow the library's default dialect, which is the Nextgen one. To use ZITADEL v4.2.0 (tested), pass the V4 dialect to the library in the program, in the class of this example:

```java
ZitadelAuth auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(System.getenv()),
        ZitadelAuthOptions.builder().dialect(new ZitadelV4Dialect()).build());
```

The classes are `com.zitadel.auth.ZitadelAuthOptions` and `com.zitadel.auth.dialect.ZitadelV4Dialect`. For more, see [the examples page](../README.md).
