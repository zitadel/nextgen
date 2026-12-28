# Tokens

```java
ZitadelTokenSource job = auth.tokens().service();                 // client credentials
ZitadelTokenSource robot = auth.tokens().assertion(userId, ZitadelKeyFileSigner.of(json), null, null, null);
ZitadelAccessToken token = job.token();                           // cached until due
auth.tokens().revoke(token);
```

`service(scopes, resource, projects, credential)` asks for a token of one API. The credential is a `ZitadelSecretCredential`, a `ZitadelSignedCredential` (`private_key_jwt`) or your own `ZitadelCredential`.

Tokens and secrets print as redacted; `reveal()` gives the value. No call that carries a token follows a redirect.
