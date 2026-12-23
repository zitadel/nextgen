locals {
  region = "europe-west3" # Frankfurt

  infra   = { id = "zitadel-cloud-infra" }
  preview = { id = "zitadel-cloud-preview" }
  staging = { id = "zitadel-cloud-staging" }

  # GitHub's numeric ids for zitadel/nextgen and its owner. Names can be
  # registered again by someone else, ids cannot.
  github_repository_id     = "1213375111"
  github_owner_id          = "70011121"
  github_infra_workflow    = "zitadel/nextgen/.github/workflows/infra.yml@refs/heads/main"
  github_infra_environment = "infra"
  github_staging_workflow  = "zitadel/nextgen/.github/workflows/cloud-staging.yml@refs/heads/main"
}
