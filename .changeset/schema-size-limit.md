---
"@zitadel/server": minor
---

Publishing a schema stores it only once every document it refers to has been fetched.

**Breaking:** A schema and the documents it refers to may be at most 50 documents and 256 KiB together. Publishing a larger one answers `sch.fetch_too_large`. A larger one that you already use stops working at sign-in, so publish a smaller revision before you upgrade.
