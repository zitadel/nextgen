# Web components

The login of the next version of Zitadel runs in web components on your own page. The library serves a proxy under `/__nextgen` and reads the session cookie.

```go
hosted, err := session.NewHosted("project-id", projectSecret, http.DefaultClient, time.Now)
if err != nil {
	return err
}
a, err := auth.New(cfg, auth.WithSessionSource(hosted))
```

Add `a.Routes()` at `/__nextgen/`. `a.RoutePatterns()` lists the paths.
