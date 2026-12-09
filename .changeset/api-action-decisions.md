---
"@zitadel/server": minor
---

An API in an application's document can declare actions with rules: each rule's `when` is a CEL condition over the call's context, its caller and the action, and decides `allow`, `deny` or `ask`; the first rule that matches decides and no match denies.
