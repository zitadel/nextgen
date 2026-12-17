---
"@zitadel/server": minor
---

`POST /deployments` now refuses a deploy that would leave existing users unable to sign in, for example a login flow that asks for a passkey the users cannot create, or a sign-in method turned off for users who hold only that method. The refusal is `400 dep.invalid` and names how many users are affected and where they get stuck.
