---
"@zitadel/components": minor
"@zitadel/config": minor
---

A login template can draw an atom from the step's data with `{% atom tag: "zl-consent", from: consent.props %}`, instead of writing each attribute by hand. The engine prepares `props` for each field, action, identifier, consent, challenge and message, so a template passes `from: f.props` or `from: consent.props`. The tag works for every atom the login draws, from the consent summary and the fields to the buttons, alerts, account chip, identity providers and passkey. An attribute written after `from:` overrides the one the tag sets: `nil` leaves it off, `true` writes it bare, and a string, empty included, sets it. The bundled `minimal` and `centered` templates and the default template use it for all of them, and a template that writes the atoms by hand still works.
