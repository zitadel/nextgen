import { execFileSync } from "node:child_process";
import {
  cpSync,
  existsSync,
  copyFileSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  renameSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { dirname, join, relative } from "node:path";
import { dir, need } from "./lifecycle.mjs";

const source = need("SOURCE");
const release = JSON.parse(readFileSync(join(dir, "public/release.json"), "utf8"));
const output = join(dir, "public");
const env = {
  ...process.env,
  CF_SITE_ORIGIN: release.launcher.NEXTGEN_SERVER_PUBLIC_BASE,
  VERCEL_ENV: "preview",
  NEXT_TELEMETRY_DISABLED: "1",
};
const manifest = {
  assets: {},
  pages: {},
  moved: JSON.parse(readFileSync(join(source, "apps/docs/lib/moved.json"), "utf8")),
};

// Keep the same depth as apps/* for tsconfig and the website's changelog sources.
// Each builder sees just its own routes. Never edit either original Next app.
const scratch = mkdtempSync(join(source, "cf-sites-"));
function stage(name, api = false) {
  const root = join(source, "apps", name);
  const cwd = join(scratch, api ? "docs-api" : name);
  const skip = new Set([
    "node_modules",
    ".next",
    ".turbo",
    ".cloudflare",
    ".source",
    "dist",
    "next-env.d.ts",
    "proxy.ts",
    api ? "app" : "app/docs/api",
  ]);
  // The API uses vinext.config.ts. The Next configuration also enables
  // static export, which must only run for the two content builds.
  if (api) skip.add("next.config.mjs");
  cpSync(root, cwd, { recursive: true, filter: (path) => !skip.has(relative(root, path)) });
  symlinkSync(join(root, "node_modules"), join(cwd, "node_modules"), "dir");
  return cwd;
}

function buildPublicWorker() {
  const cwd = stage("docs", true);
  cpSync(join(source, "apps/docs/app/docs/api"), join(cwd, "app/docs/api"), { recursive: true });
  cpSync(join(import.meta.dirname, "public-site"), cwd, { recursive: true });
  cpSync(join(import.meta.dirname, "sites.mjs"), join(cwd, "cloudflare/sites.mjs"));
  writeFileSync(join(cwd, "cloudflare/sites.json"), JSON.stringify(manifest));
  writeFileSync(join(cwd, "release.json"), JSON.stringify(release));
  // Namespace the exports so Next chunks never collide with vinext’s own assets.
  cpSync(join(output, "public"), join(cwd, "public/__site"), { recursive: true });
  execFileSync(join(cwd, "node_modules/.bin/vite"), ["build", "--config", "vinext.config.ts"], {
    cwd,
    env,
    stdio: "inherit",
  });
  cpSync(join(cwd, ".cloudflare/output"), join(output, ".cloudflare/output"), {
    recursive: true,
  });
}

// Next's export requires a literal force-static and a list of Markdown paths.
// Bind the three request-dependent renderers to this PR's canonical origin.
function staticRoute(cwd, path, body) {
  const route = join(cwd, "app", path);
  renameSync(route, join(dirname(route), path.endsWith("tsx") ? "renderer.tsx" : "renderer.ts"));
  writeFileSync(route, `export const dynamic = "force-static";\n${body}\n`);
}

function buildStatic(name) {
  const cwd = stage(name);
  if (name === "website") {
    staticRoute(cwd, "llms.txt/route.ts", 'export { GET } from "./renderer";');
  } else {
    for (const path of ["llms.txt", "mock-service-worker.js"])
      staticRoute(cwd, `docs/${path}/route.ts`, 'export { GET } from "./renderer";');
    staticRoute(
      cwd,
      "docs/og/[...slug]/route.tsx",
      'export { GET, generateStaticParams } from "./renderer";',
    );
    for (const path of ["openapi.json", "llms-full.txt"])
      staticRoute(
        cwd,
        `docs/${path}/route.ts`,
        `
        import { GET as render } from "./renderer";
        export function GET() { return render(new Request(process.env.CF_SITE_ORIGIN!)); }`,
      );
    staticRoute(
      cwd,
      "llms.mdx/docs/[[...slug]]/route.ts",
      `
      import { GET as render } from "./renderer";
      import { source } from "@/lib/source";
      export const dynamicParams = false;
      export function generateStaticParams() {
        return source.getPages().map(page => ({slug: [...page.slugs, "content.md"]}));
      }
      export function GET(_req: Request, context: RouteContext<"/llms.mdx/docs/[[...slug]]">) {
        return render(new Request(process.env.CF_SITE_ORIGIN!), context);
      }`,
    );
  }
  execFileSync(join(cwd, "node_modules/.bin/next"), ["build"], { cwd, env, stdio: "inherit" });
  return cwd;
}

async function publish(name, cwd) {
  const { pagePolicy, inlineScriptHashes } = await import(join(cwd, "csp-adapter.mjs"));
  const root = join(cwd, "dist");
  for (const file of readdirSync(root, { recursive: true, withFileTypes: true })) {
    if (!file.isFile()) continue;
    const src = join(file.parentPath, file.name);
    let key = `/${relative(root, src)}`;
    if (/^\/(?:_not-found|_global-error)/.test(key)) continue;
    if (name === "docs" && key.startsWith("/_next/")) key = `/docs${key}`;
    if (key.startsWith("/llms.mdx/docs/") && key.endsWith("/content.md")) {
      const page = key.slice("/llms.mdx".length, -"/content.md".length);
      key = page === "/docs" ? "/docs/index.md" : `${page}.md`;
    }
    if (key.endsWith(".html")) {
      let path = key.slice(0, -5);
      if (path === "/index") path = "/";
      if (name === "docs" && path === "/404") path = "/docs/404";
      key = `/__pages${path === "/" ? "/index" : path}.html`;
      const hashes = inlineScriptHashes(readFileSync(src, "utf8"));
      manifest.pages[path] = [key, pagePolicy(hashes, { toolbar: false })];
    } else manifest.assets[key] = true;
    const dest = join(output, "public", key);
    if (existsSync(dest)) throw new Error(`Duplicate asset ${key}`);
    mkdirSync(dirname(dest), { recursive: true });
    copyFileSync(src, dest);
  }
}

try {
  for (const name of ["website", "docs"]) await publish(name, buildStatic(name));
  for (const path of ["/", "/404", "/docs", "/docs/404"])
    if (!manifest.pages[path]) throw new Error(`Missing page ${path}`);
  buildPublicWorker();
  console.log(
    "Staged pages and assets",
    Object.keys(manifest.pages).length,
    Object.keys(manifest.assets).length,
  );
} finally {
  rmSync(scratch, { recursive: true, force: true });
}
