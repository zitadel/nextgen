---
"@zitadel/server": patch
---
What a region refuses before an operation runs (two `Authorization` headers, a cookie request from another origin, a create sent to a region's own address, a body over 4 MiB) is answered with the API's own codes (`req.invalid`, `auth.csrf_invalid`, `auth.scope_insufficient`, `proj.cell_forbidden`), with the region's reason in `details.reason`. Every operation's error response declares `Retry-After`, which the server sends with a `503` and a region's `502`. In the Go client an error response is now `<Operation>ErrorResponseStatusCodeWithHeaders`, with the header as `RetryAfter`. The console shows an error with a way to try again, not the sign-in page, when a region refuses its session check.
