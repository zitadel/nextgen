# The hashed, immutable assets of every staging deploy, kept so a tab that
# loaded an older deploy still finds its chunks after a rollout (version
# skew). cloud-staging.yml uploads a deploy's assets before it rolls the
# services, never overwriting, and the load balancer serves these prefixes
# from the bucket, through Cloud CDN:
#
#   /_next/static/        website (Next.js)
#   /docs/_next/static/   docs (Next.js, basePath /docs)
#   /console/assets/      console (Vite)
#
# An object's name is its URL path without the leading slash. Objects are
# never deleted on a timer: an asset that stays unchanged for months is
# still part of the live deploy, and a few MB per deploy cost cents.

locals {
  staging_asset_prefixes = ["/_next/static/", "/docs/_next/static/", "/console/assets/"]
}

resource "google_storage_bucket" "staging_assets" {
  project                     = local.staging.id
  name                        = "zitadel-cloud-staging-assets"
  location                    = upper(local.region)
  uniform_bucket_level_access = true
  public_access_prevention    = "inherited"

  depends_on = [google_project_service.staging]
}

# The assets are what every page already ships to every browser.
resource "google_storage_bucket_iam_member" "staging_assets_public" {
  bucket = google_storage_bucket.staging_assets.name
  role   = "roles/storage.objectViewer"
  member = "allUsers"
}

# Uploads, without the right to delete what an older deploy needs.
resource "google_storage_bucket_iam_member" "staging_assets_deploy" {
  for_each = toset(["roles/storage.objectCreator", "roles/storage.objectViewer"])

  bucket = google_storage_bucket.staging_assets.name
  role   = each.key
  member = google_service_account.gh_staging_deploy.member
}

resource "google_compute_backend_bucket" "staging_assets" {
  project     = local.staging.id
  name        = "staging-assets"
  bucket_name = google_storage_bucket.staging_assets.name

  # Uploads set Cache-Control: public, max-age=31536000, immutable.
  enable_cdn = true
  cdn_policy {
    cache_mode                   = "USE_ORIGIN_HEADERS"
    signed_url_cache_max_age_sec = 0
  }

  custom_response_headers = [
    "X-Cache-Status: {cdn_cache_status}",
    "X-Cache-Id: {cdn_cache_id}",
  ]
}
