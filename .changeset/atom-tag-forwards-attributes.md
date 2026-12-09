---
"@zitadel/components": minor
"@zitadel/config": minor
---

A login template can draw an atom from the step's data with `{% atom tag: "zl-consent", from: consent %}`, instead of writing each attribute by hand. The tag works for `zl-consent`, `zl-field`, `zl-checkbox` and `zl-select`. An attribute written after `from:` overrides the one the tag sets: `nil` leaves it off, `true` writes it bare, and a string, empty included, sets it. The bundled `minimal` and `centered` templates and the default template use it, and a template that writes the atoms by hand still works.
