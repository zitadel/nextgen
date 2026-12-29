# Sessions

A session is the logged-in state of one user. The library has three kinds.

The default is a sealed cookie. It needs no database. A request whose session has passed its idle or maximum lifetime is refused, and the response clears the cookie with its chunks. A stored session also has its record deleted.

A stored session keeps the data on the server. The cookie holds only the sealed session ID. Back-channel logout needs this kind, with a store that also implements `session.ZitadelSessionIndex`. The memory store does.

```go
sealer, err := credential.NewSealer(cfg.Secrets)
if err != nil {
	return err
}
store := session.NewMemoryStore()
source, err := session.NewStored(store, sealer, cfg.Lifetime, time.Now)
if err != nil {
	return err
}
a, err := auth.New(cfg, auth.WithSessionSource(source))
```

A hosted session is for the login that Zitadel hosts under `/__nextgen`. The settings of the [hosted login](web-components.md) build it.

The memory store is for development. The memory store keeps at most 100 records per user and 100000 in total; when a limit is reached, the oldest record is dropped. Implement `session.ZitadelUserSessionStore` for a database.
