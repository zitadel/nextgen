# Permissions

Ask one question about a caller.

```python
answer = auth.can(context.principal, ZitadelRole("admin"))
if not answer:
    return Response(403)
```

An answer is true only when `allowed` is true. Roles and scopes come from the token. A role counts only in a team. A caller without an active team has no roles. For rules about single objects, use a policy engine that speaks AuthZEN.

```python
decider = ZitadelAuthZenDecider(auth, ZitadelAuthZenConfig(endpoint="https://pdp.example.com"))
auth = ZitadelAuth(config, ZitadelAuthOptions(decider=decider))
```
