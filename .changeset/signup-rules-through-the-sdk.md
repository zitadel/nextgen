---
"@zitadel/server": minor
"@zitadel/sdk-core": minor
---

What sign-up asks for and the password rules are now one call: `zitadel.signup.update` in `@zitadel/sdk-core/zitadel`, and `Client.Signup.Update` in the Go SDK, change them on a deployed project at once, and `signup.get` reads them. The project settings in the console use it, for the people who sign up to Zitadel itself as well.

`POST /projects/{project_id}/releases/build` takes `base_release_id`: the new release pins what that one pins, except what the bundle carries.

**Breaking:** the server deploys its own user schema, login flow and policies to the platform project only the first time it starts. What an admin of the platform deploys after that stays, so new defaults of a later version no longer reach a platform project that exists. Emptying `oauth.client_document_hosts` no longer removes the client admission policy it deployed before.
