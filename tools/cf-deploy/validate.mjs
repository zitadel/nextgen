import { readFileSync } from "node:fs";
import { join } from "node:path";
import { previewMigrator } from "./database.mjs";
import { accessHeaders, cloudflare, dir, need, preview } from "./lifecycle.mjs";

// Exercise the controller and Access using read-only requests. No credentials
// are sent to the PR's launcher and the database is never contacted.
const { name } = preview(need("PR"));
const host = `${name}.${need("CF_SUBDOMAIN")}.workers.dev`;
const release = JSON.parse(readFileSync(join(dir, "release.json"), "utf8"));
if (release.target !== "preview" || host !== release.host) throw new Error("Unexpected target");
previewMigrator();
console.log("Preview migrator URL format verified");

const workers = cloudflare(["workers", "list", "--per-page", "100"], { quiet: true });
cloudflare(["containers", "images", "list", "--filter", `/${name}-api-base$`], { quiet: true });
console.log("Worker and registry reads succeeded");
if (JSON.parse(workers.stdout).some((worker) => worker.name === name)) {
  const headers = accessHeaders(release);
  for (const expectSuccess of headers ? [false, true] : [true]) {
    const res = await fetch(`https://${host}/console/`, {
      headers: expectSuccess ? headers : undefined,
      redirect: "manual",
      signal: AbortSignal.timeout(15000),
    });
    await res.body?.cancel();
    if (expectSuccess ? !res.ok : ![302, 303, 401, 403].includes(res.status))
      throw new Error(`Unexpected Access response (${res.status}, expectSuccess=${expectSuccess})`);
  }
  console.log(
    headers ? "Anonymous request blocked and service token accepted" : "Public console reachable",
  );
} else console.log("No matching Worker in the first page. Skipped Access checks.");
