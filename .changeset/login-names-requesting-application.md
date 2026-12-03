---
"@zitadel/components": minor
"@zitadel/config": patch
---

`<zitadel-login>` says which application the visitor signs in to when the page answers an OAuth client's authorization request: the subtitle of the step that asks who signs in reads "to continue to Acme Reports" in place of "Enter your email to continue". The client is a new `client` variable in the template context, `null` in any other flow, and a text names it through `{client}`. The default template and the `centered` branding preset show the new `client.description` text; set it to `""` in `locales` to keep the step's description. A template of your own shows the application once it uses `client` too.
