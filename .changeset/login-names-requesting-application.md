---
"@zitadel/components": minor
---

`<zitadel-login>` says which application the visitor signs in to when the page answers an OAuth client's authorization request: the first step's subtitle reads "to continue to Acme Reports" in place of "Enter your email to continue". The client is a new `client` variable in the template context, `null` in any other flow, and a text names it through `{client}`. A step shows the application where `locales` has its `<step>.description.client` text; the built-in ones cover `identifier`, `register` and `choose-register`. A `<step>.description` you wrote yourself is kept as it is, unless you write its `.client` text too.
