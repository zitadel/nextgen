# Protect against stolen tokens

A bearer token works for whoever holds it. Signed requests (RFC 9421) tie a request to a key.

`ZitadelHttpSignatureSender` signs a request. `ZitadelHttpSignatureChecker` checks it. Add the checker to an API with `.proof(checker)` or to the MCP gate with `.proof(checker)`.

`ZitadelHttpSignatureChecker` refuses a signature that was used before. It keeps the used signatures in the memory of the process. With several servers, give it a shared cache with `replay_guard(..)`.

A token with a `cnf` claim is bound to a key. It passes only a check that proves this key. The signature checker needs `cnf.jkt`, and the request must be signed with the key of that thumbprint. It does not read other members of `cnf`. `ZitadelProtectedResource::check` sees no request, so it refuses every bound token. Your own `ZitadelProofChecker` returns true from `binds_key` only when `check` proves the key.

The same guard exists for webhooks. Proof of possession with DPoP is not part of this version.
