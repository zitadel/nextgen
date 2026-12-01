---
"@zitadel/server": minor
---

The console shows whether a release turns the OAuth authorization server on. The Deploy and Redeploy drawers say On or Off for the chosen release, and the Rollback drawer for the release it restores; both name each origin whose issuer stops answering and why. A release's page shows **OAuth authorization server: On** or **Off** under Release content. In project Settings → General, each primary origin served with OAuth on shows its issuer URL for the SDK proxy, with a copy button and an **Open OAuth metadata** link; otherwise it shows Off, Unknown when the release could not be read, or No live deployment. The platform project's origins show none, since its one issuer is the server's own. Editing or removing an origin that is an issuer names the issuer URL that stops working before you confirm. The setting stays read-only in the console.
