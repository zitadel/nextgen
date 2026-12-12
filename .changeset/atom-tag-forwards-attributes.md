---
"@zitadel/components": minor
"@zitadel/config": minor
---

A login template can now draw the `<zitadel-login>` fields, buttons and other step elements from the step's data with `{% atom tag: "zl-consent", from: consent.props %}`, instead of writing each attribute by hand. See [customize the design](https://preview.zitadel.com/docs/guides/customize-design).

**Breaking:** newly ejected `minimal` and `centered` templates use `{% atom %}`. Update your Zitadel SDK (or `@zitadel/components`) and the CLI before you deploy one, or the login shows the default design. Templates you already ejected keep working.
