---
"@zitadel/server": patch
---

The cloud launcher also runs as a long-lived container on Google Cloud Run. `NEXTGEN_ENV` (`preview` or `production`; any other value gets production's rules) names the deployment instead of `VERCEL_ENV`. There the server serves the console it embeds at `/console`, keeps its own request IDs and idle timeout, and without `CRON_SECRET` purges audit events and drains background jobs itself. A Vercel deployment behaves as before.
