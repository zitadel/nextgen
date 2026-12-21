---
"@zitadel/components": patch
"@zitadel/api-mock": patch
---

The register step of the login widget no longer raises DevTools Issues. `<zl-select>` names its native control with a `<label for>` instead of an `aria-labelledby` that Chrome reports as matching no id, and the mock register step gives the name and date of birth fields `autocomplete` hints.
