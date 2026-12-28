# Sessions

The session is an encrypted cookie (`ZitadelCookieSession`), in chunks if it is long. `ZitadelStoredSession` keeps it in your `ZitadelUserSessionStore` instead, so that it can be ended from outside; `ZitadelMemoryStore` is for one process. A session without a refresh token ends with its token. `auth.middleware()` loads and renews the session and ends the cookie of one that the server refuses. The cookie, record and sealed value formats are those of the other libraries.
