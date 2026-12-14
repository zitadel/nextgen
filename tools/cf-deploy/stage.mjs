import {
  cpSync,
  existsSync,
  mkdirSync,
  readFileSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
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
release.csp = policy.value.replaceAll(" https://vercel.live", "");

mkdirSync(dir, { recursive: true });
for (const path of ["public", "docs-api"])
  rmSync(join(dir, path), { recursive: true, force: true });
writeFileSync(join(dir, "sites.json"), "{}");
// The cf CLI checks for its build plugin directly under the project root.
if (!existsSync(join(dir, "node_modules")))
  symlinkSync("../node_modules", join(dir, "node_modules"), "dir");
for (const file of [
  "package.json",
  "worker.ts",
  "routes.mjs",
  "sites.mjs",
  "cloudflare.config.ts",
  "vite.config.ts",
  "index.html",
]) {
  cpSync(join(import.meta.dirname, file), join(dir, file));
}
cpSync(join(import.meta.dirname, "Dockerfile"), join(dir, "image/Dockerfile"));
cpSync(join(source, "apps/cloud/dist/nextgen-launcher"), join(dir, "image/launcher"));
for (const name of ["index.html", "assets", "favicons"]) {
  cpSync(
    join(source, "apps/api/internal/staticui/console/dist", name),
    join(dir, "public/console", name),
    { recursive: true },
  );
}
writeFileSync(join(dir, "release.json"), JSON.stringify(release));
console.log("Preparing", release.name, release.slot);
