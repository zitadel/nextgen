---
"@zitadel/components": minor
"@zitadel/config": minor
---

A login template can now draw any `<zitadel-login>` element from the step's data with `{% atom tag: "zl-consent", from: consent.props %}`, instead of writing each attribute by hand. See [customize the design](https://preview.zitadel.com/docs/guides/customize-design).

**Breaking:** the `minimal` and `centered` templates now use `{% atom %}`. Upgrade `@zitadel/components` in your app before you deploy either one, or the login shows the default design.
