---
"@zitadel/components": minor
"@zitadel/config": minor
---

A login template can now draw the `<zitadel-login>` fields, buttons and other step elements from the step's data with `{% atom tag: "zl-consent", from: consent.props %}`, instead of writing each attribute by hand. See [customize the design](https://preview.zitadel.com/docs/guides/customize-design).

**Breaking:** newly ejected `minimal` and `centered` templates use `{% atom %}`. Update your Zitadel SDK (or `@zitadel/components`) and the CLI before you deploy one, or the login shows the default design. Templates you already ejected keep working. The manifest exports are removed: `manifestRegistry`, `findManifest`, `listKnownTags`, every `zl*Manifest` and the `@zitadel/components/manifests` entry point. Read an atom's attributes, parts, slots and events from `ATOMS` in `@zitadel/config/atoms`. The template validator also rejects a `{% atom %}` attribute the atom does not take, where it used to drop it with a warning at render.
