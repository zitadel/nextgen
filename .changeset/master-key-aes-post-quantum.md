---
"@zitadel/server": minor
---

Master keys are now AES-256 keys (a symmetric JSON Web Key, `{"kty":"oct",...}`) that wrap project keys with `A256KW`, which a quantum computer does not break. A server that generates its own key writes `master-keys/master-key.jwk` instead of an RSA `master-key.pem`. RSA master keys keep working, so an existing deployment starts and decrypts as before, but the server logs a warning while an RSA key is the one that encrypts. To move, configure an AES-256 key with `use_for_encryption: true` and keep the RSA key for decryption until the background re-wrap has run (`docs/operations/encryption-keys.md`, "Rotating from an RSA master key").
