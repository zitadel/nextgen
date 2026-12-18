---
"@zitadel/server": minor
---

A passkey created in a flow that collected no identifier, such as after the user signed in with a provider or with a passkey they already have, is now labeled with the user's identifier (the property the user schema marks with `x-identifier`) instead of "Passkey account".
