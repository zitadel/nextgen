# MCP example

A to-do list as an MCP server, protected by `ZitadelMcpServlet`. The tools need the scopes `todos:read` to list, `todos:write` to add and `todos:delete` to delete.

| Command | What it does |
| --- | --- |
| `make serve` | Builds the example and starts the server at `http://localhost:3002/mcp`. |

It needs the variables of `.env.example`, in a `.env` file in this folder, and a ZITADEL instance whose tokens carry those scopes.

## Use ZITADEL v4

The examples follow the library's default dialect, which is the Nextgen one. To use ZITADEL v4.2.0 (tested), pass the V4 dialect to the library in the program, in the class of this example:

```java
ZitadelAuth auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(System.getenv()),
        ZitadelAuthOptions.builder().dialect(new ZitadelV4Dialect()).build());
```

The classes are `com.zitadel.auth.ZitadelAuthOptions` and `com.zitadel.auth.dialect.ZitadelV4Dialect`. For more, see [the examples page](../README.md).
