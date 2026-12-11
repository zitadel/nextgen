---
"@zitadel/server": patch
---

A flow step submitted without an `Origin` header no longer takes its passkey origin from an `X-Forwarded-Host` the server cannot vouch for. A forwarded host is believed when it repeats `Host` or names the server's public base or a console origin; any other one must be one of the project's origins, as an `Origin` must, or the step is refused with `proj.origin_not_allowed`. An app whose proxy forwards its own host keeps working once that host is a project origin, as it already must be for its browsers.
