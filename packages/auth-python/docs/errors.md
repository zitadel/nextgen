# Errors

Every error of the library is a `ZitadelAuthError` with a code.

```python
try:
    send = client.connect(server, owner=user_id)
except ZitadelAuthError as error:
    if error.code != "login_required":
        raise
    redirect_to(error.login_url)
```

`temporary` tells that the same call can work later. `http_status` gives the status that a guard sends. No message holds a secret or a token.
