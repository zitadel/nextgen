---
"@zitadel/server": minor
"@zitadel/api": minor
---

The clients can now read every error that a deployment or a rate-limited flow request returns.

**Breaking:** in the Go client, the 429 response of getFlowStep and submitFlowStep is now FlowTooManyRequests instead of TooManyRequests. Update any type switch that names it.
