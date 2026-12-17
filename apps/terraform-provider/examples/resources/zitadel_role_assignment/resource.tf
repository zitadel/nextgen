# Lets the members of a team administer the project.
resource "zitadel_role_assignment" "acme_admins" {
  role    = "admin"
  team_id = zitadel_team.acme.id
}

# A time-limited read-only role assignment for a user.
resource "zitadel_role_assignment" "auditor" {
  role       = "viewer"
  user_id    = zitadel_user.ada.id
  expires_at = "2027-06-30T00:00:00Z"
}
