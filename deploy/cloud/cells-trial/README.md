# Cells try-out on Google Cloud

A sandbox root for [the load balancer plan](../../../docs/design/cloud/cells-global-load-balancer.md),
step 6: the platform and every cell in
[`deploy/cells/cells.json`](../../cells/cells.json), each a Cloud Run service
in its own region with its own Cloud SQL instance, behind one global
load balancer whose URL map is [`deploy/cells/urlmap.json`](../../cells/urlmap.json).
It runs in the preview project only, keeps its state on the machine that
applies it, and is torn down after the try-out. The hosted cloud runs on
Vercel and is untouched.

It creates billable resources (one Cloud SQL instance and one always-on
Cloud Run instance per cell, a load balancer, Cloud NAT per region).

## Run it

It needs a domain you can point at the load balancer. Without one the load
balancer serves plain HTTP on its address, where a browser does not keep the
console's `__Host-` session cookie, so nobody can sign in to add a cell.

From the repository root, signed in with `gcloud` to `zitadel-cloud-preview`:

1. The infrastructure, the image repository and the empty secrets, without the domain, which gives
   you the address. It creates every cell in `cells.json`, so take out one
   left over from local testing first, and regenerate the URL map.

   ```sh
   cd deploy/cloud/cells-trial && tofu init && tofu apply
   tofu output -raw url   # http://ADDRESS
   ```

2. The domain. Point its A record, and no other address, at `ADDRESS`, then
   apply again. `terraform.tfvars` is gitignored and every later apply reads
   it; without it, an apply takes the certificate and HTTPS away.

   ```sh
   echo 'domain = "cells.example.com"' > terraform.tfvars   # your domain
   tofu apply
   gcloud compute ssl-certificates describe cells-trial --global \
     --project=zitadel-cloud-preview --format='get(managed.status)'
   cd -
   ```

   Wait until the status is `ACTIVE`, up to an hour once the record is
   public, and HTTPS answers, up to 30 minutes later
   ([Google's guide](https://docs.cloud.google.com/load-balancing/docs/ssl-certificates/google-managed-certs)).
   Do it before step 4: `deploy.sh` gives the services `tofu output url` as
   their public base.

3. The secrets of each cell (database login, master key; the platform's root
   account too).

   ```sh
   deploy/cloud/cells-trial/set-secrets.sh eu1
   deploy/cloud/cells-trial/set-secrets.sh us1
   ```

   If one fails, run it again: it sets a new database password and keeps the
   stored master key and root account. A cell that already runs needs a
   deploy afterwards, to read the new password.

4. The image, and the platform. Cloud Run runs only `linux/amd64` images,
   which a Mac with Apple silicon does not build by default.

   The `cells-trial` repository it goes to is part of step 1. Pushing needs
   `roles/artifactregistry.writer` on it, or the project's Owner or Editor.
   Cloud Run pulls from it without a grant, as it is in the same project.

   ```sh
   IMAGE=$(cd deploy/cloud/cells-trial && tofu output -raw images)/nextgen-cells:trial-$(git rev-parse --short HEAD)
   gcloud auth configure-docker "${IMAGE%%/*}"   # once per machine
   docker build --platform linux/amd64 -f deploy/cells/Dockerfile -t "$IMAGE" . &&
     docker push "$IMAGE"
   IMAGE=$IMAGE deploy/cloud/cells-trial/deploy.sh eu1
   URL=$(cd deploy/cloud/cells-trial && tofu output -raw url)
   ```

5. Add `us1` on the platform, once everything above is done: its join token
   is shown once and valid for 15 minutes. If it expires before `us1` joins,
   add the cell again under a new id, from `cells.json` on.

   Only a platform admin's console session adds a cell, signed in within the
   last 15 minutes; an access token gets `401`. Sign in to `$URL/console` as
   the root account (`~/.zitadel/cloud/cells-trial/admin.json`) and run this
   in the browser's console. It prints the join token:

   ```js
   (async () => {
     const csrf = await (await fetch("/api/v1/platform/sessions/me/csrf")).json();
     const answer = await fetch("/api/v1/platform/cells", {
       method: "POST",
       headers: { "content-type": "application/json", "x-zitadel-csrf": csrf.csrf_token },
       body: JSON.stringify({ id: "us1", jurisdiction: "us", url: location.origin }),
     });
     const cell = await answer.json();
     console.log(cell.join_token ?? cell);
   })()
   ```

   Store the token. Run this line by itself and paste the token: it is not
   echoed, and stays out of the shell's history and every command line.

   ```sh
   (read -rs TOKEN && printf %s "$TOKEN" | deploy/cloud/cells-trial/set-secrets.sh us1 --join-token)
   ```

   Then start `us1`, which joins with it:

   ```sh
   IMAGE=$IMAGE deploy/cloud/cells-trial/deploy.sh us1
   ```

6. Through the load balancer: `us1` is listed once it has joined, and takes a
   project. Every create names its residency.

   ```sh
   curl -fsS "$URL/api/v1/platform/residencies"
   pnpm run cli -- login --server "$URL"
   pnpm run cli -- project create --server "$URL" --residency us1 \
     --name trial --origin http://localhost:3000 --cwd "$(mktemp -d)"
   ```

`pnpm e2e:cells` still assumes the Compose stack: it reads the bootstrap's
state from `deploy/cells/.data-e2e/` and stops and starts the `platform`
container. Pointing it at `$URL` needs a mode that signs the root in with
its password and skips the restart scenarios; that is part of the try-out.

## Add a cell

This is the experiment: count the steps and the files.

1. Add `{ "id": "au1", "jurisdiction": "au", "region": "australia-southeast1" }`
   to `deploy/cells/cells.json`, regenerate the URL map and give `au1` its
   service in `apps/api/cmd/cloud-router/cellsrouter_test.go`
   ([Add a cell](../../cells/README.md#add-a-cell), which also says why it is
   not `ap1`).
2. `tofu apply`, which again creates every cell in the list, then
   `set-secrets.sh au1`. For a region that `subnet_regions` in
   [`network.tf`](network.tf) lacks, the plan fails and asks for it at the
   end of that list, so the live subnets keep their ranges.
3. Add `au1` on the platform, store its join token and deploy it: step 5
   above, with `au1` and `au` for `us1` and `us`.

## Tear it down

```sh
DRY_RUN=1 deploy/cloud/cells-trial/deploy.sh --delete   # names the services, deletes none
deploy/cloud/cells-trial/deploy.sh --delete             # fails when one is left
gcloud compute addresses list --project=zitadel-cloud-preview \
  --filter='purpose=SERVERLESS AND subnetwork~cells-trial'
cd deploy/cloud/cells-trial && tofu destroy
tofu state list   # empty once everything is gone
```

`tofu destroy` deletes the image repository with its images.

Both scripts work only in the project of `tofu output project`, and stop
before any cloud call when `PROJECT` names another. `deploy.sh` replaces and
deletes only services with the label `trial=cells`. It fails on another
service with the same name and leaves it alone.

Cloud Run releases a deleted service's addresses in the subnet only
[one to two hours later](https://docs.cloud.google.com/run/docs/configuring/vpc-direct-vpc#cannot-delete-subnet).
Wait until the address list is empty, then destroy. A `tofu destroy` that ran
earlier stops at the subnet and leaves it and the network behind: run it
again later, until `tofu state list` prints nothing.

Then remove the domain's A record.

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
- **No request logs of sign-in callbacks.** Their URLs carry the sign-in's
  `code` and `state`, so the load balancer logs no requests and
  [`logging.tf`](logging.tf) keeps Cloud Run's entries for `/idp/` out of the
  project's `_Default` log sink. A sink of the project's own needs the same
  exclusion.
- **No regional failover.** Each cell runs in one region with one zonal
  database. While its region is down its projects are unavailable; see
  [When a region is down](../../../docs/design/cloud/cells-global-load-balancer.md#when-a-region-is-down).
- One project for every cell. ADR 104 §9 wants a project per production
  cell; see the plan's open decisions.

## Checks

```sh
cd deploy/cloud/cells-trial && tofu fmt -check && tofu init -backend=false && tofu validate
PATH=<a stand-in tofu>:$PATH DRY_RUN=1 IMAGE=x deploy/cloud/cells-trial/deploy.sh   # renders services/*.yaml
```
