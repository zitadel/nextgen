# Permissions

Ask one question about a caller.

```python
if not auth.can(context.principal, ZitadelRole("admin")):
    return Response(403)
```

`can` returns a boolean, and `decide` returns the whole answer with its reason. `can_all` and `decide_all` do the same for many objects. Roles and scopes come from the token. A role counts only in a team. A caller without an active team has no roles. For rules about single objects, use a policy engine that speaks AuthZEN.

```python
decider = ZitadelAuthZenDecider(auth, ZitadelAuthZenConfig(endpoint="https://pdp.example.com"))
auth = ZitadelAuth(config, ZitadelAuthOptions(decider=decider))
```
