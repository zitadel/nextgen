# Cloud Run logs every request with its URL, query included, and cannot be
# told not to. An IdP callback's query carries the sign-in's code and state,
# so its entries are dropped before they are stored. This is an exclusion of
# the project's _Default sink: a sink of the project's own that takes request
# logs needs the same one.
resource "google_logging_project_exclusion" "callbacks" {
  name        = "cells-trial-idp-callbacks"
  description = "The cells try-out's IdP callbacks, whose URLs carry code and state."
  filter = join(" AND ", [
    "log_id(\"run.googleapis.com/requests\")",
    "resource.type=\"cloud_run_revision\"",
    "resource.labels.service_name=(${join(" OR ", [for c in local.cells : "\"${c.service}\""])})",
    "httpRequest.requestUrl:\"/idp/\"",
  ])

  depends_on = [google_project_service.cells]
}
