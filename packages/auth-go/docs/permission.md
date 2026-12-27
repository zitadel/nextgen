# Permissions

Ask one question about a caller.

```go
caller, _ := guard.PrincipalFrom(r.Context())
answer, err := a.Can(ctx, caller, permission.Role("admin"))
if err != nil || !answer.Allowed {
	http.Error(w, "forbidden", http.StatusForbidden)
	return nil
}
```

Roles and scopes come from the token. A role counts only in a team. A caller without an active team has no roles. For rules about single objects, use a policy engine that speaks AuthZEN.

```go
decider, err := authzen.New(a, authzen.ZitadelAuthZenConfig{Endpoint: "https://pdp.example.com"})
if err != nil {
	return err
}
a, err = auth.New(cfg, auth.WithDecider(decider))
```
