---
"@zitadel/server": minor
"@zitadel/api": minor
---

The API's OpenAPI document lists each operation's errors under the HTTP status code the server answers them with. It leaves out errors an operation can never return and includes every error a deployment or a flow returns. The responses themselves do not change.

**Breaking:** in the Go client (`go.zitadel.com/zitadel/v5`), each documented status of an operation has its own response type, such as `GetProjectNotFound`, holding one variant per error code that status can carry. Statuses every operation shares have shared types, such as `UnauthorizedResponse`. Update type switches to the new types, and read the error from the variant (`res.(*api.GetProjectNotFound).ProjNotFound.Code`) instead of from the response. A status an operation does not document now comes back as the call's `err`, an `*api.ErrorDetailsStatusCode` with the status and the error body, instead of as `res`. The 429 response of getFlowStep and submitFlowStep is now `*FlowTooManyRequestsHeaders` instead of `*TooManyRequestsHeaders`. The `ClientdocInvalid`, `ClientdocNotAdmitted`, `ClientdocUnavailable` and `AuthreqCodeNotIssued` types are gone.
