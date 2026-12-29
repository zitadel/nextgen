# Sessions

A session is the logged-in state of one user. The library has three kinds.

The default is a sealed cookie. It needs no database.

A stored session keeps the data on the server. The cookie holds only the sealed session ID. Back-channel logout needs this kind, with a store that also implements `ZitadelSessionIndex`. The memory store does.

```python
source = ZitadelStoredSession(
    store=ZitadelMemoryStore(),
    sealer=ZitadelSealer(config.secrets),
    lifetime=config.lifetime,
    clock=system_clock,
)
auth = ZitadelAuth(config, ZitadelAuthOptions(session_source=source))
```

A hosted session is for the login that ZITADEL hosts under `/__nextgen`. The settings of the [hosted login](web-components.md) build it.

The memory store is for development. It keeps at most 100 records per user and 100000 in total, removes expired records on create, and refuses creates over the total limit. Implement `ZitadelUserSessionStore` for a database.
