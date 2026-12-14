import { cpSync, mkdirSync, readFileSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { dir, need, plan } from "./lifecycle.mjs";

const source = need("SOURCE");
const release = plan({
  target: need("TARGET"),
  pr: process.env.PR,
  subdomain: need("CF_SUBDOMAIN"),
  version: process.env.VERSION,
  sha: need("SHA"),
  run: need("GITHUB_RUN_ID"),
  attempt: need("GITHUB_RUN_ATTEMPT"),
});
const { services } = JSON.parse(readFileSync(join(source, "vercel.json"), "utf8"));
const policy = services.console.headers
  .flatMap((group) => group.headers)
  .find((header) => header.key === "Content-Security-Policy");
if (!policy?.value) throw new Error("Missing console policy");

// Every project gets a separate build output and deploy command. The public
// service uses vinext's own Vite build in build-sites.mjs.
const units = process.argv.slice(2);
for (const unit of units) {
  if (!Object.hasOwn(release.workers, unit)) throw new Error("Unknown build target");
  const root = join(dir, unit);
  rmSync(root, { recursive: true, force: true });
  mkdirSync(root, { recursive: true });
  if (unit === "public") {
    writeFileSync(join(root, "release.json"), JSON.stringify(release));
    continue;
  }
  symlinkSync("../../node_modules", join(root, "node_modules"), "dir");
  for (const file of ["package.json", "cloudflare.config.ts", "vite.config.ts", "routes.mjs"]) {
    cpSync(join(import.meta.dirname, file), join(root, file));
  }
  cpSync(join(import.meta.dirname, `${unit}.ts`), join(root, "worker.ts"));
  const metadata = { ...release, unit };
  // Preserve a pre-split preview's inactive SQLite namespace until the PR
  // is retired. New gateways have neither a namespace nor a Container.
  if (
    unit === "gateway" &&
    release.target === "preview" &&
    release.name === process.env.CF_PREVIEW_KEEP_NAMESPACE
  ) {
    metadata.keepNamespace = true;
    cpSync(join(import.meta.dirname, "gateway.ts"), join(root, "gateway.ts"));
    cpSync(join(import.meta.dirname, "legacy-gateway.ts"), join(root, "worker.ts"));
  }
  if (unit === "api") {
    cpSync(join(import.meta.dirname, "Dockerfile"), join(root, "image/Dockerfile"));
    cpSync(join(source, "apps/cloud/dist/nextgen-launcher"), join(root, "image/launcher"));
  }
  if (unit === "console") {
    metadata.csp = policy.value.replaceAll(" https://vercel.live", "");
    cpSync(join(import.meta.dirname, "index.html"), join(root, "index.html"));
    for (const name of ["index.html", "assets", "favicons"]) {
      cpSync(
        join(source, "apps/api/internal/staticui/console/dist", name),
        join(root, "public/console", name),
        { recursive: true },
      );
    }
  }
  writeFileSync(join(root, "release.json"), JSON.stringify(metadata));
}
// A partial local build must never be deployed as a complete release.
if (units.includes("gateway")) writeFileSync(join(dir, "release.json"), JSON.stringify(release));
else rmSync(join(dir, "release.json"), { force: true });
console.log("Preparing", release.name, release.slot, units.join(", "));
