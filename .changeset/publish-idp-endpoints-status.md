---
"@zitadel/server": patch
"@zitadel/api": patch
---

publishIdp now lists idp.endpoints_partial under 400, the status it sends. The IdpEndpointsPartialError class now matches both the 400 and the 500 answer, and extends ApiError instead of HttpInternalServerError.
