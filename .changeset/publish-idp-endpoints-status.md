---
"@zitadel/server": minor
"@zitadel/api": minor
---

publishIdp now lists idp.endpoints_partial under 400, the status it sends.

**Breaking:** IdpEndpointsPartialError now matches both the 400 and the 500 answer, and extends ApiError instead of HttpInternalServerError. It no longer has a static status, so compare the status of the thrown error instead. Match it with instanceof IdpEndpointsPartialError. In the Go client, the 500 response of publishIdp is now InternalServerErrorResponse instead of PublishIdpInternalServerError.
