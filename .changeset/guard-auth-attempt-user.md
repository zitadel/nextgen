---
"@zitadel/server": patch
---

Two requests on the same sign-in can no longer bind its credentials to different users: once a password, passkey or provider sign-in is verified on an auth attempt, the database refuses to change the attempt's user, and refuses a credential verified for any user but the attempt's. A request that loses this race gets `auth_attempt.invalid_request`, or restarts its flow.
