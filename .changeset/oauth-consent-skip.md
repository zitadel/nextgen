---
"@zitadel/server": patch
---

Add `oauth.consent_skip` (`NEXTGEN_OAUTH_CONSENT_SKIP`, on by default): whether a remembered consent skips the consent step for a client whose identity is assured. With it off, every client is asked, with the person's last answer ticked. The hosted cloud runs with it off until people can revoke a consent from the Console.
