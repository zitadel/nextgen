---
"@zitadel/server": minor
---

Each limit under `password_hasher.limits` has its own setting and default, such as `bcrypt.max_cost`, so a server that changes one keeps the others.

**Breaking:** The default limits on a project's password hashing method and on stored hashes are lower: 4 passes over 128 MiB for argon2, cost 13 for bcrypt, cost 17 for scrypt, 1,400,000 rounds for PBKDF2 and 500,000 for SHA-2. Above them, a password no longer signs in until it is reset, and a project cannot set passwords until it chooses another method with `updateProject`. To keep a dearer method, raise its limit before you upgrade.
