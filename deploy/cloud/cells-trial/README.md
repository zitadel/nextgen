# Cells try-out on Google Cloud

A sandbox root for [the load balancer plan](../../../docs/design/cloud/cells-global-load-balancer.md),
step 6: the platform and every cell in
[`deploy/cells/cells.json`](../../cells/cells.json), each a Cloud Run service
in its own region with its own Cloud SQL instance, behind one global
load balancer whose URL map is [`deploy/cells/urlmap.json`](../../cells/urlmap.json).
It runs in the preview project only, keeps its state on the machine that
applies it, and is torn down after the try-out. `base/`, staging and
production are untouched.

It creates billable resources (one Cloud SQL instance and one always-on
Cloud Run instance per cell, a load balancer, Cloud NAT per region).

## Run it

From the repository root, signed in with `gcloud` to `zitadel-cloud-preview`:

```sh
# 1. The infrastructure and the empty secrets.
cd deploy/cloud/cells-trial && tofu init && tofu apply && cd -

# 2. The secrets of each cell (database login, master key; the platform's
#    root account too).
deploy/cloud/cells-trial/set-secrets.sh eu1
deploy/cloud/cells-trial/set-secrets.sh us1

# 3. The image, and the platform.
IMAGE=europe-west3-docker.pkg.dev/zitadel-cloud-infra/cloud/nextgen-cells:trial-$(git rev-parse --short HEAD)
docker build -f deploy/cells/Dockerfile -t "$IMAGE" . && docker push "$IMAGE"
IMAGE=$IMAGE deploy/cloud/cells-trial/deploy.sh eu1

# 4. Add us1 on the platform and store its one-time join token: sign in to
#    $URL/console as the root account (~/.zitadel/cloud/cells-trial/admin.json),
#    make a personal access token, then
URL=$(cd deploy/cloud/cells-trial && tofu output -raw url)
curl -fsS -X POST "$URL/api/v1/platform/cells" -H "Authorization: Bearer $PAT" \
  -H 'content-type: application/json' -d "{\"id\":\"us1\",\"jurisdiction\":\"us\",\"url\":\"$URL\"}" |
  node -e 'process.stdout.write(JSON.parse(require("fs").readFileSync(0)).join_token)' |
  deploy/cloud/cells-trial/set-secrets.sh us1 --join-token
IMAGE=$IMAGE deploy/cloud/cells-trial/deploy.sh us1

# 5. Through the load balancer: a create in us1, and its project's paths.
curl -fsS -X POST "$URL/api/v1/projects?residency=us1" -H 'content-type: application/json' -d '{"name":"trial"}'
```

`pnpm e2e:cells` still assumes the Compose stack: it reads the bootstrap's
state from `deploy/cells/.data-e2e/` and stops and starts the `platform`
container. Pointing it at `$URL` needs a mode that signs the root in with
its password and skips the restart scenarios; that is part of the try-out.

## Add a cell

This is the experiment: count the steps and the files.

1. Add `{"id": "ap1", "jurisdiction": "sg", "region": "asia-southeast1", "nearest": false}`
   to `deploy/cells/cells.json`, and regenerate the URL map
   (`go test ./cmd/cloud-router -run TestCellsURLMapMatchesTheCommittedFile -update` in `apps/api`).
2. `tofu apply`, then `set-secrets.sh ap1`.
3. Create `ap1` on the platform and store its join token (step 4 above,
   with `ap1`), then `deploy.sh ap1`.
4. Once it serves, set `"nearest": true`, regenerate and `tofu apply`.

## Tear it down

```sh
deploy/cloud/cells-trial/deploy.sh --delete
cd deploy/cloud/cells-trial && tofu destroy
```

## What it does not show

- **Cloud Run does not check the cells' ID tokens here.** A cell sends one
  (`NEXTGEN_CELL_PLATFORM_AUTH=google`), but Cloud Run checks
  `X-Serverless-Authorization` only on a service with invoker IAM on, and the
  platform's service must have it off: the load balancer's requests carry no
  identity. The platform's ingress admits only the load balancer and the
  project's VPC, and the load balancer refuses `/_cp`, so only a cell (or
  anything else in the VPC) reaches `/_cp`; the cell's signed assertion stays
  the boundary there, as everywhere else. To have Cloud Run check the token,
  serve `/_cp` from a second service of the platform's image with invoker
  IAM on, and grant each cell's service account `roles/run.invoker` on it.
- One project for every cell. ADR 103 §9 wants a project per production
  cell; see the plan's open decisions.

## Checks

```sh
cd deploy/cloud/cells-trial && tofu fmt -check && tofu init -backend=false && tofu validate
PATH=<a stand-in tofu>:$PATH DRY_RUN=1 IMAGE=x deploy/cloud/cells-trial/deploy.sh   # renders services/*.yaml
```
