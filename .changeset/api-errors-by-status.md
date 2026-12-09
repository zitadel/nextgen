---
"@zitadel/server": minor
---

The API's OpenAPI document lists each operation's errors under the HTTP status code the server answers them with, instead of one `default` response with no status. The responses themselves do not change. In the Go client (`go.zitadel.com/zitadel/v5`), each documented status of an operation has its own error type, such as `GetProjectNotFound`, and a status an operation does not document comes back as the call's error, an `*api.ErrorDetailsStatusCode`.
