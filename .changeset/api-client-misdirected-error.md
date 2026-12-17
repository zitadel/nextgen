---
"@zitadel/api": minor
---

The client throws `HttpMisdirectedRequestError` for a `421` response, which a cell answers when a request reaches it for another cell's project. Its code class, `CellMisdirectedError`, is generated into `@zitadel/api/generated/errors`.
