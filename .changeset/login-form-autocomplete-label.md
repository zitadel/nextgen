---
"@zitadel/components": patch
---

`<zl-select>` names its native control with a `<label for>` instead of an `aria-labelledby` that Chrome DevTools reports as matching no element id, so the register step of the login widget raises one fewer DevTools Issue.
