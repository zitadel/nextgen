# The documents of the project's .zitadel/ directory, as the zitadel CLI
# deploys them. Any document can also be written with jsonencode(). An apply
# saves them in one step and serves them on every primary origin; it removes
# nothing they leave out.
resource "zitadel_configuration" "shop" {
  schemas          = [file("${path.module}/.zitadel/schemas/human-user.json")]
  flow_definitions = [file("${path.module}/.zitadel/flows/default-login.json")]

  connections = [jsonencode({
    slug         = "google"
    protocol     = "oidc"
    display_name = "Google"
    oidc = {
      issuer = "https://accounts.google.com"
      # A Terraform string writes the ${{ NAME }} variable reference as $${{ NAME }}.
      client_id     = "$${{ GOOGLE_CLIENT_ID }}"
      client_secret = "$${{ GOOGLE_CLIENT_SECRET }}"
      scopes        = ["openid", "profile", "email"]
    }
  })]

  oauth   = jsonencode({ enabled = true })
  message = "Sign in with Google"

  # The variables the documents reference must exist before they are applied.
  depends_on = [
    zitadel_variable.google_client_id,
    zitadel_variable.google_client_secret,
  ]

  # Apply again in the same run when a primary origin is added or a variable
  # changes: the origin serves nothing, and a rotated secret is not served,
  # until the next apply.
  lifecycle {
    replace_triggered_by = [
      zitadel_project_origin.app,
      zitadel_variable.google_client_id,
      zitadel_variable.google_client_secret,
    ]
  }
}
