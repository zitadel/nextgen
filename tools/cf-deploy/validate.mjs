import { readFileSync } from "node:fs";
import { join } from "node:path";
import { previewMigrator } from "./database.mjs";
import { cloudflare, dir, need, preview } from "./lifecycle.mjs";

// Exercise the controller and Access using read-only requests. No credentials
// are sent to the PR's launcher and the database is never contacted.
const { name } = preview(need("PR"));
const host = `${name}.${need("CF_SUBDOMAIN")}.workers.dev`;
const release = JSON.parse(readFileSync(join(dir, "release.json"), "utf8"));
if (release.target !== "preview" || host !== release.host) throw new Error("Unexpected target");
previewMigrator();
console.log("Preview migrator URL format verified");

const workers = cloudflare(["workers", "list", "--per-page", "100"], { quiet: true });
cloudflare(["containers", "images", "list", "--filter", `/${name}-base$`], { quiet: true });
console.log("Worker and registry reads succeeded");
if (JSON.parse(workers.stdout).some((worker) => worker.name === name)) {
  const headers = {
    "CF-Access-Client-Id": need("CF_ACCESS_CLIENT_ID"),
    "CF-Access-Client-Secret": need("CF_ACCESS_CLIENT_SECRET"),
  };
  for (const authenticated of [false, true]) {
    const res = await fetch(`https://${host}/console/`, {
      headers: authenticated ? headers : {},
      redirect: "manual",
      signal: AbortSignal.timeout(15000),
    });
    await res.body?.cancel();
    if (authenticated ? !res.ok : ![302, 303, 401, 403].includes(res.status))
      throw new Error(`Unexpected Access response (${res.status}, authenticated=${authenticated})`);
  }
  console.log("Anonymous request blocked and service token accepted");
} else console.log("No matching Worker in the first page. Skipped Access checks.");
