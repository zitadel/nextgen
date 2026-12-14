import { removeHyperdrive } from "./wasm/hyperdrive.mjs";
import { appendFileSync } from "node:fs";
import { join } from "node:path";
import { checkName, previewMigrator } from "./database.mjs";
import { cloudflare, lifetime, need, preview, pscale, run, workerPattern } from "./lifecycle.mjs";

const repository =
  /^cloudflare-build\/[a-f0-9]{12}\/(nextgen-cf-pr-[1-9]\d{0,9})(?:-api|-wasm)?-base$/;
const servicePattern = /^(nextgen-cf-pr-([1-9]\d{0,9}))-(?:api|console|public|wasm)$/;
const roleName = /^ng_cf_pr_([1-9]\d{0,9})_\d+_\d+$/;

function list(args) {
  const data = JSON.parse(cloudflare(args, { quiet: true }).stdout);
  if (!Array.isArray(data)) throw new Error("Unexpected Cloudflare response");
  return data;
}

function inventory() {
  const workers = [];
  for (let page = 1; ; page++) {
    const batch = list(["workers", "list", "--per-page", "100", "--page", String(page)]);
    workers.push(...batch);
    if (batch.length < 100) break;
  }
  const images = list(["containers", "images", "list", "--filter", repository.source]);
  const roles = [];
  for (let page = 1; ; page++) {
    const batch = pscale(
      "list",
      "--name",
      "ng_cf_pr_",
      "--page",
      String(page),
      "--per-page",
      "100",
    );
    if (!Array.isArray(batch)) throw new Error("Unexpected role list");
    roles.push(...batch);
    if (batch.length < 100) break;
  }
  return { workers, images, roles };
}

export function candidates({ workers, images, roles }, now = Date.now()) {
  const numbers = new Set();
  for (const worker of workers) {
    const match = workerPattern.exec(worker.name);
    if (match && Date.parse(worker.deployed_on) + lifetime <= now) numbers.add(match[1]);
    // The gateway's timestamp owns the lifetime. An interrupted rollout can
    // leave one or more private services behind.
    const service = servicePattern.exec(worker.name);
    if (service) {
      const [, name, pr] = service;
      if (!workers.some((w) => w.name === name) && Date.parse(worker.deployed_on) + lifetime <= now)
        numbers.add(pr);
    }
  }
  // Failed deploys can leave images or credentials without a Worker.
  for (const image of images) {
    const name = repository.exec(image.name)?.[1];
    if (name && !workers.some((w) => w.name === name)) numbers.add(workerPattern.exec(name)[1]);
  }
  for (const role of roles) {
    const pr = roleName.exec(role.name)?.[1];
    if (
      pr &&
      Date.parse(role.created_at) + lifetime <= now &&
      !workers.some((w) => w.name === preview(pr).name)
    )
      numbers.add(pr);
  }
  return [...numbers];
}

export function resources(pr, { workers, images, roles }) {
  const { name } = preview(pr);
  const worker = workers.find((w) => w.name === name);
  const services = workers.filter((w) => servicePattern.exec(w.name)?.[1] === name);
  const tags = images
    .filter((image) => repository.exec(image.name)?.[1] === name)
    .flatMap((image) =>
      image.tags.map((tag) => {
        if (!/^[a-f0-9]{12}$/.test(tag)) throw new Error("Unexpected registry tag");
        return `${image.name}:${tag}`;
      }),
    );
  const ids = roles
    .filter((role) => roleName.exec(role.name)?.[1] === pr)
    .map((role) => {
      if (!/^[a-zA-Z0-9]+$/.test(role.id)) throw new Error("Unexpected role ID");
      return role.id;
    });
  return { worker, services, tags, ids };
}

function removeServices(services) {
  for (const worker of services.toSorted(
    (a, b) => Number(a.name.endsWith("-wasm")) - Number(b.name.endsWith("-wasm")),
  )) {
    const args = ["workers", "delete", worker.id, "--force"];
    if (/-(?:api|wasm)$/.test(worker.name)) args.push("--delete-containers");
    cloudflare(args);
  }
}

async function clean(pr) {
  const { ref } = preview(pr);
  const current = inventory();
  const { worker, services, tags, ids } = resources(pr, current);
  // Re-read under the same concurrency lock as deploy. Close events are
  // invalid after a reopen, and scheduled jobs can wait behind a refresh.
  if (need("GITHUB_EVENT_NAME") === "pull_request") {
    const state = run(
      "gh",
      ["api", `repos/${need("GITHUB_REPOSITORY")}/pulls/${pr}`, "--jq", ".state"],
      { quiet: true, env: { GH_TOKEN: need("GH_TOKEN") } },
    ).stdout.trim();
    if (state !== "closed") return;
  } else if (!candidates(current).includes(pr)) return;
  if (!worker && !services.some((w) => w.name.endsWith("-api")) && !tags.length && !ids.length) {
    removeServices(services);
    await removeHyperdrive(pr);
    return;
  }
  const binary = join(need("RUNNER_TEMP"), "launcher");
  const migrator = previewMigrator();
  console.log("Retiring PR", pr, checkName(binary, pr, migrator));
  // Stop serving first. Keep registry tags until last so an interrupted
  // removal is discoverable on the next sweep.
  if (worker) cloudflare(["workers", "delete", worker.id, "--force"]);
  removeServices(services);
  run(binary, ["drop-preview", "--", ref], {
    quiet: true,
    env: { CLOUD_MIGRATOR_DATABASE_URL: migrator.href },
  });
  for (const id of ids) pscale("delete", id, "--force");
  for (const tag of tags) cloudflare(["containers", "images", "delete", tag, "--force"]);
  // Hyperdrive has a separate permission. A failure must still be reported,
  // but it cannot block database, credential or image removal. The preview
  // launcher force-closes any remaining pooled connections on drop.
  await removeHyperdrive(pr);
}

if (import.meta.main) {
  if (process.argv[2] === "list") {
    const prs =
      need("GITHUB_EVENT_NAME") === "pull_request" ? [need("PR")] : candidates(inventory());
    for (const pr of prs) preview(pr);
    appendFileSync(need("GITHUB_OUTPUT"), `prs=${JSON.stringify(prs)}\n`);
  } else if (process.argv[2] === "delete") await clean(need("PR"));
  else throw new Error("Expected list or delete");
}
