# language: en
# Executable acceptance for #3294 NEW ACs — declared local web create.
# Spa/native are Coming soon until a later unlock (not #3410 tip create).

@applications-create @issue-3294
Feature: zitadel application create (declared web client)

  Background:
    Given the working directory is a Zitadel project root (--cwd defaults to cwd)
    And ZITADEL_URL, ZITADEL_PROJECT_ID and the project credential resolve from the env cascade
    And ZITADEL_ISSUER is set to the app origin (for example http://localhost:3000)

  # ---------------------------------------------------------------------------
  # Interactive happy path — web only
  # ---------------------------------------------------------------------------

  @web @interactive
  Scenario: Interactive create — Website with a backend (declared)
    Given ZITADEL_PROJECT_ID is set to "prj_01HEXAMPLE"
    And `.zitadel/applications/acme-dashboard.json` does not exist
    When the developer runs `zitadel application create` on a TTY
    Then the CLI asks "What's your product called?"
    When the developer answers "Acme Dashboard"
    Then the CLI asks "What are you connecting first?"
    And the choices are:
      | label                  | state    |
      | Website with a backend | enabled  |
      | Browser-only app       | disabled |
      | Mobile or desktop app  | disabled |
      | Help me choose         | enabled  |
    And "Browser-only app" and "Mobile or desktop app" show hint "Coming soon"
    When the developer chooses "Website with a backend"
    Then the CLI asks "Sign-in callback URL"
    And the choices include "http://localhost:3000/auth/callback"
    And the choices include "http://localhost:3000/api/auth/callback/zitadel"
    And the choices include "Custom…"
    When the developer chooses "http://localhost:3000/auth/callback"
    Then the CLI asks "Add another redirect URI?"
    When the developer answers No
    Then the CLI does not ask for a sign-out return URL
    And the CLI does not ask "Allowed origin"
    And the CLI does not ask "Write credentials to a .env file?"
    And the CLI prints that the Application was declared locally
    And the file `.zitadel/applications/acme-dashboard.json` exists
    And that file has a confidential client slug "web"
    And that client has an opaque client_id (not derived from the slug)
    And that client has secret "${{ ACME_DASHBOARD_WEB_CLIENT_SECRET }}"
    And the CLI prints the OAuth issuer as "{ZITADEL_ISSUER}/__nextgen/oauth/{project_id}"
    And the CLI prints the Client ID and sign-in callback
    And the CLI does not print a one-shot client secret value
    And the CLI does not overwrite ZITADEL_ISSUER in any env file
    And the next steps suggest in order:
      | step |
      | variable set ACME_DASHBOARD_WEB_CLIENT_SECRET --secret |
      | deploy --dry-run |
      | deploy -m "…" |

  @help-me-choose @web
  Scenario: Help me choose → Website with a backend
    Given ZITADEL_PROJECT_ID is set
    When the developer runs `zitadel application create` on a TTY
    And answers a product name
    And chooses "Help me choose"
    Then the CLI asks "Does sign-in run in a browser, or as an installed app?"
    When the developer chooses "Browser"
    Then the CLI asks "Does your server keep a client secret?"
    When the developer chooses "Yes"
    Then the CLI prints that it is using preset web
    And the CLI continues with the web sign-in callback prompts
    And creation writes `.zitadel/applications/<slug>.json`

  @help-me-choose @coming-soon
  Scenario: Help me choose → Browser-only is Coming soon
    Given ZITADEL_PROJECT_ID is set
    When the developer chooses "Help me choose"
    And chooses "Browser"
    And chooses "No" for "Does your server keep a client secret?"
    Then the command refuses with Coming soon for spa
    And no application file is written

  @help-me-choose @coming-soon
  Scenario: Help me choose → Installed app is Coming soon
    Given ZITADEL_PROJECT_ID is set
    When the developer chooses "Help me choose"
    And chooses "Installed app"
    Then the command refuses with Coming soon for native
    And no application file is written

  # ---------------------------------------------------------------------------
  # Missing project / issuer
  # ---------------------------------------------------------------------------

  @missing-project @no-input @errors
  Scenario: Non-interactive — missing ZITADEL_PROJECT_ID fails without prompting
    Given ZITADEL_PROJECT_ID is unset in every cascade source
    When the developer runs `zitadel application create --preset web --name "Acme" --redirect-uri http://localhost:3000/auth/callback --non-interactive`
    Then the command exits non-zero
    And the error states that ZITADEL_PROJECT_ID is not set for the environment
    And the CLI does not ask any question

  @errors
  Scenario: Missing ZITADEL_ISSUER fails before questions or dry-run
    Given ZITADEL_ISSUER is unset
    When the developer runs `zitadel application create --preset web --name "Acme" --redirect-uri http://localhost:3000/auth/callback --dry-run --non-interactive`
    Then the command exits non-zero
    And the error states that ZITADEL_ISSUER is not set

  # ---------------------------------------------------------------------------
  # --non-interactive success
  # ---------------------------------------------------------------------------

  @no-input @web
  Scenario: --non-interactive success — declared web
    Given ZITADEL_PROJECT_ID is set
    And ZITADEL_ISSUER is set
    And `.zitadel/applications/acme-dashboard.json` does not exist
    When the developer runs `zitadel application create --preset web --name "Acme Dashboard" --redirect-uri http://localhost:3000/auth/callback --non-interactive`
    Then the CLI never prompts
    And `.zitadel/applications/acme-dashboard.json` is written
    And if local OAuth was off, `.zitadel/oauth/oauth.json` is enabled (takes effect on deploy)
    And human output names the file path, OAuth issuer, Client ID, and callback
    And the CLI tells the developer to set the secret variable, then preview and deploy
    And the CLI tells the developer to test sign-in after deploy

  @no-input @web @json
  Scenario: --json next_commands order
    Given ZITADEL_PROJECT_ID is set
    And ZITADEL_ISSUER is set
    When the developer runs `zitadel application create --preset web --name "Acme Dashboard" --redirect-uri http://localhost:3000/auth/callback --json --non-interactive`
    Then the envelope status is "ok"
    And data.path is ".zitadel/applications/acme-dashboard.json"
    And data.client.secret_variable is "ACME_DASHBOARD_WEB_CLIENT_SECRET"
    And data.next_commands[0] is variable set … --secret for that name
    And data.next_commands[1] includes deploy --dry-run
    And data.next_commands[2] includes deploy with a message flag
    And the envelope does not include a plaintext client secret

  @multi-redirect @no-input
  Scenario: Repeated --redirect-uri (not commas)
    Given ZITADEL_PROJECT_ID is set
    When the developer runs:
      """
      zitadel application create --name "Acme Dashboard" --preset web \
        --redirect-uri http://localhost:3000/auth/callback \
        --redirect-uri https://app.example.com/auth/callback \
        --non-interactive
      """
    Then creation succeeds
    And both redirect URIs are in the declared client's redirect_uris
    And a single comma-separated --redirect-uri value is not treated as two URIs

  # ---------------------------------------------------------------------------
  # --non-interactive / missing values and Coming soon
  # ---------------------------------------------------------------------------

  @no-input @errors
  Scenario: --non-interactive missing --name
    Given ZITADEL_PROJECT_ID is set
    When the developer runs `zitadel application create --preset web --redirect-uri http://localhost:3000/auth/callback --non-interactive`
    Then the command exits non-zero
    And the error includes "Missing required flag --name"

  @no-input @errors
  Scenario: --non-interactive missing --preset
    Given ZITADEL_PROJECT_ID is set
    When the developer runs `zitadel application create --name "Acme" --redirect-uri http://localhost:3000/auth/callback --non-interactive`
    Then the command exits non-zero
    And the error includes "Missing required flag --preset"

  @no-input @errors
  Scenario: --non-interactive missing --redirect-uri
    Given ZITADEL_PROJECT_ID is set
    When the developer runs `zitadel application create --preset web --name "Acme" --non-interactive`
    Then the command exits non-zero
    And the error includes "Missing required flag --redirect-uri (repeat for more)"

  @no-input @errors
  Scenario: --non-interactive lists every missing required flag at once
    Given ZITADEL_PROJECT_ID is set
    When the developer runs `zitadel application create --non-interactive`
    Then the command exits non-zero
    And the error lists --name, --preset, and --redirect-uri together

  @no-input @errors @coming-soon
  Scenario: --preset spa is Coming soon
    Given ZITADEL_PROJECT_ID is set
    When the developer runs `zitadel application create --preset spa --name "Acme" --redirect-uri http://localhost:5173/callback --non-interactive`
    Then the command exits non-zero
    And the error includes "coming soon"
    And no application file is written

  @no-input @errors @coming-soon
  Scenario: --preset native is Coming soon
    Given ZITADEL_PROJECT_ID is set
    When the developer runs `zitadel application create --preset native --name "Acme" --redirect-uri com.acme.tunes:/callback --non-interactive`
    Then the command exits non-zero
    And the error includes "coming soon"
    And no application file is written

  @no-input @errors
  Scenario: --origin with --preset web is refused
    Given ZITADEL_PROJECT_ID is set
    When the developer runs `zitadel application create --preset web --name "Acme" --redirect-uri http://localhost:3000/callback --origin http://localhost:3000 --non-interactive`
    Then the command exits non-zero
    And the error states that --origin only applies to spa

  # ---------------------------------------------------------------------------
  # Declared slug conflict / dry-run / oauth enable / post-create journey
  # ---------------------------------------------------------------------------

  @errors @web
  Scenario: Refuses when the declared slug file already exists
    Given `.zitadel/applications/acme-dashboard.json` already exists
    When the developer runs `zitadel application create --preset web --name "Acme Dashboard" --redirect-uri http://localhost:3000/auth/callback --non-interactive`
    Then the command exits non-zero
    And the error states the slug already has a declared application
    And the existing file is not overwritten

  @dry-run @web
  Scenario: --dry-run writes nothing
    Given `.zitadel/applications/acme-dashboard.json` does not exist
    When the developer runs `zitadel application create --preset web --name "Acme Dashboard" --redirect-uri http://localhost:3000/auth/callback --dry-run --non-interactive`
    Then the envelope (or human output) says it would create the application
    And `.zitadel/applications/acme-dashboard.json` is still absent
    And `.zitadel/oauth/oauth.json` is unchanged by this run

  @oauth @web
  Scenario: Enables local OAuth when it was off
    Given local OAuth settings are missing or enabled is false
    When the developer creates a web application non-interactively
    Then `.zitadel/oauth/oauth.json` has enabled true
    And the CLI says the authorization server takes effect on deploy

  @journey @web
  Scenario: After create — set secret, preview, deploy, then test sign-in
    Given a successful declared web create
    When the developer runs the suggested `variable set <NAME> --secret` with a secret value
    And runs `deploy --dry-run`
    And runs `deploy -m "add web application"`
    Then the release includes the declared application
    And after deploy the developer can test sign-in with the Client ID and callback
    And changing the callback later means editing the file and redeploying

  # ---------------------------------------------------------------------------
  # Out of scope on this tip (documented, not shipped)
  # ---------------------------------------------------------------------------

  @out-of-scope
  Scenario Outline: Not part of declared-web create on tip #3410
    Then the following is out of scope for this acceptance lane:
      | item |
      | Live spa/native create |
      | --application-env-file |
      | publishApplication / one-shot secret paste as the default path |
      | Backend / OpenAPI / #3409 API changes |
      | --register opt-in registered path |
