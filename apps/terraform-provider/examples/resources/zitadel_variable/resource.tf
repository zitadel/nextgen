# A secret, referenced by a document of a zitadel_configuration as ${{ GOOGLE_CLIENT_SECRET }}.
# value_wo is write-only: it is never stored in the Terraform state.
resource "zitadel_variable" "google_client_secret" {
  name             = "GOOGLE_CLIENT_SECRET"
  kind             = "primary"
  value_wo         = var.google_client_secret
  value_wo_version = "2026-12-01"
}

# A plain value.
resource "zitadel_variable" "google_client_id" {
  name  = "GOOGLE_CLIENT_ID"
  kind  = "primary"
  value = "1234567890-abc.apps.googleusercontent.com"
}

variable "google_client_secret" {
  type      = string
  sensitive = true
  ephemeral = true
}
