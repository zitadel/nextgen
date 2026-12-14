---
"@zitadel/server": patch
"@zitadel/api": patch
---

The clients can now read every error that a deployment or a rate-limited flow request returns. In the Go client, the 429 response of getFlowStep and submitFlowStep is now FlowTooManyRequests.
