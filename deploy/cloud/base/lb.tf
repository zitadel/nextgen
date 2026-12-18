# What staging's and production's load balancers share. The routes come
# from vercel.json by the router's own reading of it
# (apps/api/cmd/cloud-router, urlmap): routes.json is that output, and the
# router's tests fail when it no longer matches vercel.json. Regenerate it
# with
#
#   go test ./cmd/cloud-router -run TestURLMapMatchesTheCommittedRoutes -update
#
# from apps/api.

locals {
  routes = jsondecode(file("${path.module}/routes.json"))

  # One route rule per match, in vercel.json's order: a URL map tries rules
  # by priority, and the first that matches wins, as on Vercel.
  route_rules = flatten([
    for route in local.routes.routes : [
      for match in route.matches : {
        service  = try(route.service, null)
        redirect = try(route.redirect, null)
        match    = match
      }
    ]
  ])

  lb_services = toset(["server", "cloud-functions", "docs", "website"])

  # The hashed assets each environment's bucket serves, ahead of every rule
  # vercel.json makes:
  #
  #   /_next/static/        website (Next.js)
  #   /docs/_next/static/   docs (Next.js, basePath /docs)
  #   /console/assets/      console (Vite)
  asset_prefixes = ["/_next/static/", "/docs/_next/static/", "/console/assets/"]

  # Browsers keep to HTTPS for two years, as Vercel tells them.
  hsts = "Strict-Transport-Security: max-age=63072000"
}
