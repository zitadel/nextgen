resource "zitadel_user" "ada" {
  # The revision of the human-user schema the configuration serves.
  schema = zitadel_configuration.shop.revision_ids["schema/human-user"]
  attributes = jsonencode({
    email = "ada@example.com"
  })
}
