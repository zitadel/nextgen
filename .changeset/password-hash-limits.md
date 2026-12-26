---
"@zitadel/server": minor
---

Each limit under `password_hasher.limits` has its own setting and default, such as `bcrypt.max_cost`, so a server that changes one keeps the others.

**Breaking:** The default limits on password hashing are lower: 4 passes over 128 MiB with 16 threads for argon2, cost 14 for bcrypt, cost 17 for scrypt, 1,500,000 rounds for PBKDF2, 656,000 for SHA-2 and 2^20 for phpass. A password whose stored hash is above them no longer signs in until it is reset, a project whose method is above them cannot set passwords until `updateProject` changes the method, and a server whose own method is above them does not start. A password of more than 256 bytes no longer signs in either.

**Upgrading a server:** To keep a dearer method, raise its limit when you upgrade. The names of the limits have underscores now, such as `max_cost` for `maxcost` and `NEXTGEN_PASSWORD_HASHER_LIMITS_BCRYPT_MAX_COST`, and the old ones are ignored.
