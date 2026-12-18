# Production's bucket of hashed web assets, as staging's
# (staging-assets.tf). Once the repository variable CLOUD_PRODUCTION is
# "on", cloud-staging.yml uploads every main build's assets here too, before
# any environment rolls the build, so a commit promoted to production finds
# its chunks already in place.

resource "google_storage_bucket" "production_assets" {
  project                     = local.production.id
  name                        = "zitadel-cloud-production-assets"
  location                    = upper(local.region)
  uniform_bucket_level_access = true
  public_access_prevention    = "inherited"

  depends_on = [google_project_service.production]
}

# The assets are what every page already ships to every browser.
resource "google_storage_bucket_iam_member" "production_assets_public" {
  bucket = google_storage_bucket.production_assets.name
  role   = "roles/storage.objectViewer"
  member = "allUsers"
}

# Main's build uploads, without the right to delete or overwrite what an
# older deploy needs.
resource "google_storage_bucket_iam_member" "production_assets_upload" {
  for_each = toset(["roles/storage.objectCreator", "roles/storage.objectViewer"])

  bucket = google_storage_bucket.production_assets.name
  role   = each.key
  member = google_service_account.gh_staging_deploy.member
}

resource "google_compute_backend_bucket" "production_assets" {
  project     = local.production.id
  name        = "production-assets"
  bucket_name = google_storage_bucket.production_assets.name

  # Uploads set Cache-Control: public, max-age=31536000, immutable.
  enable_cdn = true
  cdn_policy {
    cache_mode                   = "USE_ORIGIN_HEADERS"
    signed_url_cache_max_age_sec = 0
  }

  custom_response_headers = [
    "X-Cache-Status: {cdn_cache_status}",
    "X-Cache-Id: {cdn_cache_id}",
    local.hsts,
  ]
}
