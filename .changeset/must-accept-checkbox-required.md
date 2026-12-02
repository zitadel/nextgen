---
"@zitadel/server": patch
"@zitadel/components": patch
"@zitadel/config": patch
---

`<zitadel-login>` marks a checkbox the user schema pins to `const: true`, such as accepting terms, with the required asterisk and blocks the step until it is ticked. The flow API now returns that rule as `validation.const` on the field.
