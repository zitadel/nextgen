locals {
  region = "europe-west3" # Frankfurt

  infra = {
    id     = "zitadel-cloud-infra"
    number = "42811773565"
  }
  preview = {
    id     = "zitadel-cloud-preview"
    number = "204556312500"
  }
  staging = {
    id     = "zitadel-cloud-staging"
    number = "937911952827"
    domain = "staging.zitadel.io"
  }
  # zitadel-cloud-production (395620579970) holds nothing yet. It is added
  # once previews run, with the control plane only.

  # GitHub's numeric ids for zitadel/nextgen and its owner. Names can be
  # registered again by someone else, ids cannot.
  github_repository_id     = "1213375111"
  github_owner_id          = "70011121"
  github_infra_workflow    = "zitadel/nextgen/.github/workflows/infra.yml@refs/heads/main"
  github_infra_environment = "infra"
  github_staging_workflow  = "zitadel/nextgen/.github/workflows/cloud-staging.yml@refs/heads/main"
}
