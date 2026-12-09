# Sign in with an identity provider

Four changes in one `applyLoginConfig`, after one `setVariables`.

1. **The credentials**, which the provider's console issues for a web app
   whose redirect URI is `<app origin>/__nextgen/idp/<slug>/callback`, one
   per origin the app runs at. Ask the user for them; never invent one.
   `setVariables` with `GOOGLE_CLIENT_ID` and `GOOGLE_CLIENT_SECRET`, the
   secret with `secret: true`. Take the secret from the user or their secret
   store and write it nowhere else.

2. **The connection**, in `set.idps`:

   ```json
   {
     "slug": "google",
     "protocol": "oidc",
     "template": "google",
     "display_name": "Google",
     "claim_mapping": {"email": "email"},
     "verified_claims": {"email": "email_verified"},
     "oidc": {
       "issuer": "https://accounts.google.com",
       "client_id": "${{ GOOGLE_CLIENT_ID }}",
       "client_secret": "${{ GOOGLE_CLIENT_SECRET }}",
       "scopes": ["openid", "profile", "email"]
     }
   }
   ```

   A company IdP is the same with its own `slug`, `issuer` (which answers
   `<issuer>/.well-known/openid-configuration`) and no `template`.

3. **The user schema**, whole: `x-auth-methods.sso` set to `{"enabled":
   true, "providers": ["google"]}`.

4. **The login flow**, whole:
   - On each step that offers sign-in (the login and register steps), add
     `"sso_providers": ["google"]` and these transitions, `done` being the
     step with `complete`:
     `"sso_authenticated": {"target": "done"}`,
     `"sso_user_not_found": {"target": "register-sso"}`,
     `"user_already_exists": {"target": "sso-conflict"}`.
   - Add the step that creates a user on their first sign-in with the
     provider, asking what registration asks for:

     ```json
     {"name": "register-sso", "fields": ["email"],
      "actions": [{"name": "submit", "kind": "submit", "primary": true, "text_key": "register-sso.action.submit"}],
      "on_success": "create_user_with_sso",
      "transitions": {"submit": {"target": "done"}, "user_already_exists": {"target": "sso-conflict"}}}
     ```

   - Add the step shown when the provider's email already has an account,
     offering only the methods the schema enables:

     ```json
     {"name": "sso-conflict", "fields": ["x-auth-methods#password"],
      "actions": [
        {"name": "submit", "kind": "submit", "primary": true, "text_key": "sso-conflict.action.submit"},
        {"name": "sign_in", "kind": "navigate", "text_key": "sso-conflict.action.sign_in"}],
      "sso_providers": ["google"],
      "transitions": {
        "submit": {"target": "done"},
        "sso_authenticated": {"target": "done"},
        "user_already_exists": {"target": "sso-conflict"},
        "sign_in": {"target": "identifier", "purpose": "login"},
        "sso_user_not_found": {"target": "register-sso"}}}
     ```

The button shows on the app's sign-in at once. The app's SDK must proxy
`/__nextgen` (the default), where the provider returns.
