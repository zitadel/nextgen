# Sessions

By default the whole session is in an encrypted cookie, split into at most nine parts. Every library of Zitadel writes the same format.

`ZitadelAuth::builder(..).session_store(store)` keeps sessions in your own store. The cookie then holds only the sealed session ID. A store implements `ZitadelUserSessionStore` and `ZitadelSessionIndex`. Test it with `testkit::test_session_store` and `testkit::test_session_index`.

A request whose session has passed its idle or maximum lifetime is refused, and the response clears the session cookie with its parts. A stored session also has its record deleted.

The library renews the access token shortly before it expires. When several servers run, give them a shared `cache` and `locker`, so that one refresh token is used only once.

A hosted session keeps the session at the server. The settings of the [hosted login](web-components.md) build it.
