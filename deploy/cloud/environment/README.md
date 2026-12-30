# deploy/cloud/environment

Staging and production of the hosted cloud on Google Cloud: one definition,
applied to each on its own, with a state of its own. [`environments.tf`](environments.tf)
holds all that differs between them. Each has a project,
`zitadel-cloud-staging` and `zitadel-cloud-production`, with one Cloud Run
service per component (`server`, `cloud-functions`, `docs`, `website`) behind
one global load balancer, and one database.

- **Routes.** On the environment's own hostname the load balancer's URL map
  routes as `vercel.json` does. Every other hostname is a
  [project's](#projects-hostnames) and goes to the server. Cloud CDN caches
  what the services mark cacheable; Cloud Armor limits each address as
  [Vercel's firewall](../../../docs/runbooks/cloud.md#4-firewall-rules) does.
  The services take traffic from the load balancer only.
- **`routes.json`** is generated from `vercel.json` by the router's `urlmap`
  command. A test fails when the two drift; in `apps/api`,
  `go test ./cmd/cloud-router -update` writes it again.
- **Identities.** Each service and the release job runs as an identity of its
  own (`project.tf`). Only the server and the release job read secrets and
  reach the database, and only the release job reads the migrator's URL.
- **Assets.** A bucket keeps every build's hashed assets (`_next/static`,
  `docs/_next/static`, `console/assets`), and the load balancer serves those
  paths from it, so an open tab of an older deploy still finds its chunks.
- **Builds.** Both run the same images, built for production
  (`NEXTGEN_ENV=production`): what waits for its functions is left out of the
  console, and billing and support answer `cloud.not_live` instead of from
  mocks. The load balancer tells search engines to leave staging out.
- **Telemetry.** No collector runs: the server and the Next.js apps send their
  traces and metrics to Google themselves, and logs go to Cloud Logging
  through stdout.

The services and their images are not here: the deploy workflows own them
([releases](../release/README.md)).

## Projects' hostnames

A project can answer on hostnames of its own, such as its hosted login's: a
default one under a domain of ours, and the customer's own. The load balancer
needs no rule for either. It sends every hostname that is not the
environment's to the server, with all its paths, and the server knows whose
it is. What a hostname needs is a certificate, or the TLS handshake fails:

- **Default hostnames** are one label under `projects_domain`, which one
  wildcard certificate and one DNS record cover, however many projects there
  are. Production's domain is not chosen yet. Take one that is not under
  `zitadel.com`: a page on a project's hostname could set cookies for the
  parent domain, and so for our console. Put it on the
  [Public Suffix List](https://publicsuffix.org/) before customers use it, so
  that browsers treat each project as a site of its own.
- **A customer's own domain** needs a certificate of its own, with an entry in
  the load balancer's certificate map, made while the cloud runs once the
  customer has proven the domain. Nothing makes them yet. OpenTofu must not:
  it leaves entries alone that it did not make. Customers point a CNAME at a
  name of ours, never an A record at the address, so the address can change.

To try a domain on staging by hand, with a hostname whose DNS you control:

```sh
export CLOUDSDK_CORE_PROJECT=zitadel-cloud-staging
host=login.example.com
id=try-example-com
gcloud certificate-manager dns-authorizations create "$id" --domain="$host" --type=per-project-record
# The CNAME that proves the hostname to Google:
gcloud certificate-manager dns-authorizations describe "$id" --format='value(dnsResourceRecord)'
gcloud certificate-manager certificates create "$id" --domains="$host" --dns-authorizations="$id"
gcloud certificate-manager maps entries create "$id" --map=staging --hostname="$host" --certificates="$id"
# ACTIVE once the CNAME above is found; a FAILED one is not tried again, so make it anew.
gcloud certificate-manager certificates describe "$id" --format='value(managed.state)'
```

Then point the hostname's own CNAME at a name under
`projects.staging.zitadel.io`. Delete the entry, the certificate and the
authorization after, in that order.

## Staging

After [turning Google Cloud on](../base/README.md#turning-it-on):

1. Run `infra.yml` on `main` for `staging` with `apply`. The database costs
   money from here, used or not.
2. Add the records of the output `dns_records` to the domain's zone, without a
   proxy in front of them: `staging.zitadel.io`'s, and those of
   `*.projects.staging.zitadel.io` to try projects' hostnames.
3. Run `deploy/cloud/base/set-secrets.sh staging`.
4. Run `cloud-staging.yml`. From then on every push to `main` deploys.

## Production

Production serves `preview.zitadel.com`. Google issues its certificate before
the domain points here, so the first deploy is checked at the load balancer's
address. Bringing it up, in order:

1. Once, by hand, as a project owner: let `tf-apply` manage the project and
   `tf-plan` read it, which neither can grant itself.

   ```sh
   grant() { # identity role
     gcloud projects add-iam-policy-binding zitadel-cloud-production \
       --member="serviceAccount:$1@zitadel-cloud-infra.iam.gserviceaccount.com" \
       --role="$2" --condition=None
   }
   grant tf-apply roles/owner
   grant tf-plan roles/viewer
   grant tf-plan roles/iam.securityReviewer
   ```

2. Run `infra.yml` on `main` for `production` with `apply`. Its output
   `dns_records` names the two records for the domain's zone.
3. Check that `zitadel.com` has no CAA record, or one that allows
   `pki.goog` (Google Trust Services issues the certificate). Add the
   certificate's CNAME (`_acme-challenge.preview.zitadel.com`) only, keep it
   for good (renewals use it), and wait until `gcloud certificate-manager
   certificates describe production --project=zitadel-cloud-production`
   says `ACTIVE`.
4. `deploy/cloud/base/set-secrets.sh production`, once: every secret at
   version 1, which `deploy/cloud/production/env.sh` pins. A second full
   run writes version 2 and a new database password, which the pinned
   version 1 no longer matches: after any run, compare
   `gcloud secrets versions list <secret> --project=zitadel-cloud-production`
   with `env.sh`.
5. Set the repository variables `CLOUD_PRODUCTION_ADDRESS` (the output
   `address`) and `CLOUD_PRODUCTION` = `on`, and copy what staging's bucket
   already holds, so an older commit promoted later finds its chunks too:

   ```sh
   gcloud storage cp --recursive --no-clobber \
     "gs://zitadel-cloud-staging-assets/*" gs://zitadel-cloud-production-assets/
   ```

6. Let one push to `main` deploy staging (it now also uploads to
   production's asset bucket), then run `cloud-promote.yml` and merge its
   pull request: `cloud-production.yml` deploys and checks
   `https://preview.zitadel.com` at the load balancer's address.
7. Lower the TTL of `preview.zitadel.com` ahead of time, then replace its
   CNAME to Vercel with an A record to the address, and delete
   `CLOUD_PRODUCTION_ADDRESS`.

## Running it by hand

```sh
cd deploy/cloud/environment
export TF_VAR_env=staging    # or production
tofu init -reconfigure
tofu plan
tofu test                    # both environments, with no credentials
```
