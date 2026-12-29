---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/cli": minor
"@zitadel/config": minor
---

An app can now draw its own login, in any language, and leave the rest to Zitadel. Three new calls from your server do it: `createSignIn` signs a person in with a password or a passkey, `verifySignIn` sends a further proof such as the second factor, and `createSignUp` creates the account and signs its owner in. Each answer says whether the person is signed in and what they can do next, so requiring a second factor later needs no change in your app. No stored login flow is needed. See [Sign in](https://preview.zitadel.com/docs/reference/api/sign-in).

The sign-up policy has a new setting `open`: `false` refuses every sign-up, also one through a login flow or a provider such as Google. Its `challenge` also takes `turnstile`, your own Cloudflare Turnstile widget, which `createSignUp` checks with the secret key in the project's secret variable `TURNSTILE_SECRET_KEY`. A release that has both `turnstile` and a flow that signs people up is refused, because a flow cannot show the widget.

When a project has no login flow and had none before, `zitadel deploy` no longer warns that its users cannot sign in. It still does for the users of a user schema that the release leaves out, because no login can sign them in.
