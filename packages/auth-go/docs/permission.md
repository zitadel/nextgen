# Permissions

Ask one question about a caller.

```go
caller, _ := guard.PrincipalFrom(r.Context())
allowed, err := a.Can(ctx, caller, permission.Role("admin"))
if err != nil || !allowed {
	http.Error(w, "forbidden", http.StatusForbidden)
	return nil
}
```

`Can` and `CanAll` answer with a boolean; `CanAll` is true only when every object is allowed. `Decide` and `DecideAll` give the whole answer, with the reason. An error always means no.

Roles and scopes come from the token. A role counts only in a team. A caller without an active team has no roles, and a role that belongs to no team never passes. An empty role or scope name is refused, even when the application decider would say yes. For rules about single objects, give `auth.WithDecider` a decider of your own, which answers the actions on objects.
