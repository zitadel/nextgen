---
"@zitadel/components": patch
---

On a code step, Enter in `<zl-code>` now submits the action that sent the code even when it is not the step's primary action, that action's button reads "Verify" wherever it sits, and an empty code box says the code is missing instead of asking for a new one. The login component also ships en/de/it texts for the email-flow steps the login config skill teaches (`verify`, `forgot`, `totp`, `new_password`).
