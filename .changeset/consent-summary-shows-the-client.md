---
"@zitadel/components": patch
---

The consent step of `<zitadel-login>` always shows who asks, who published the app's name, where the answer goes, the API and the warning about an app on the visitor's own device. A custom login template can still place and word the summary, but values it leaves out of `<zl-consent>`, or sets itself, are replaced with the step's own.
