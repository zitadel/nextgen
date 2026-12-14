---
"@zitadel/server": minor
---

The MCP endpoint serves `zitadel-add-login`, which takes an agent through adding sign-up and sign-in to an app: it asks the user how their users sign in, creates the project with `zitadel project create` so the secret stays in files and never reaches the agent, wires the app with the framework's SDK skill, deploys the login configuration and hands over the claim link.
