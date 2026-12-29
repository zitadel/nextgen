# Sessions

A session is the logged-in state of one user. The library has three kinds.

The default is a sealed cookie. It needs no database.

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

The memory store is for development. It keeps at most 100 records per user and 100000 in total, removes expired records on create, and refuses creates over the total limit. Implement `session.ZitadelUserSessionStore` for a database.
