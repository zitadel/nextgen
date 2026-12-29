# With a personal access token, owning_team_id names the team that owns the
# project: leave it out otherwise. Other resources take the project's ID as
# their project_id.
resource "zitadel_project" "shop" {
  name          = "shop"
  seed_defaults = false # zitadel_release.shop provides the schema and flow

  password_hash = {
    algorithm = "argon2id"
    time      = 3
    memory    = 65536
    threads   = 4
  }
}
