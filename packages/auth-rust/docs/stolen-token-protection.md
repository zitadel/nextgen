# Protect against stolen tokens

A bearer token works for whoever holds it. Signed requests (RFC 9421) tie a request to a key.

`ZitadelHttpSignatureSender` signs a request. `ZitadelHttpSignatureChecker` checks it. Add the checker to an API with `.proof(checker)` or to the MCP gate with `.proof(checker)`.

`ZitadelHttpSignatureChecker::replay_guard(..)` refuses a signature that was used before. The guard is off unless you set it. With several servers, use a shared cache.

The same guard exists for webhooks. Proof of possession with DPoP is not part of this version.
