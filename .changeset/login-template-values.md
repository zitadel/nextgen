---
"@zitadel/components": minor
"@zitadel/config": minor
"@zitadel/cli": minor
---

A login template can write a field, an action or an error from words that are ready to use: `{{ f.label }}`, `{{ f.error }}`, `{{ f.help }}`, `{{ a.label }}`, `{{ err.text }}`, and `a.loading` on the one button a submit in flight started. The template still writes every element and attribute itself. The `minimal` and `centered` designs use them, and drop the labels the login now fills in from its own text: the consent summary's row labels, the passkey prompt's and the "Continue with {name}" of the provider buttons. A label the template writes is kept, and templates you already ejected keep working. `@zitadel/config/atoms` lists each component's attributes, parts, slots and events.

**Breaking:** newly ejected `minimal` and `centered` templates read these values. Update your Zitadel SDK (or `@zitadel/components`) before you deploy one: an older login renders them without labels or errors. `zitadel deploy` also rejects a template that writes an attribute a `<zl-*>` component does not take, or a `<zl-*>` element that does not exist, where the login used to drop it without a word.
