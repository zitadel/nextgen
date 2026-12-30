// The vercel.json of the cells trial: one Vercel project with a container
// service per cell, each in its own region, routed by urlmap.json at Vercel's
// edge. It starts from the repo-root vercel.json, so the trial's console,
// headers and server routes are the hosted cloud's.
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

const DOCKERFILE = "apps/api/cmd/cloud-launcher/Dockerfile";
const LAUNCHER = "apps/cloud/dist/nextgen-launcher";
const CRONS = { "/cron/jobs": "*/1 * * * *", "/cron/events-retention": "17 * * * *" };

const read = (path) =>
  JSON.parse(readFileSync(fileURLToPath(new URL(path, import.meta.url)), "utf8"));

/**
 * A URL map's match rule as the source and conditions of a Vercel rewrite. Its
 * paths and values hold nothing a pattern reads as anything but itself.
 */
function condition(match) {
  const source = match.full
    ? match.full
    : match.prefix
      ? `${match.prefix}(.*)`
      : match.template
          .split("/")
          .map((part) => (part === "**" ? "(.*)" : part === "*" ? "([^/]+)" : part))
          .join("/");
  const has = [];
  for (const { name, exact, prefix } of match.headers ?? []) {
    // A rewrite has no method condition. The one rule that names a method is
    // a create, and POST is the only method of its path.
    if (name === ":method") continue;
    has.push({
      type: "header",
      key: name.toLowerCase(),
      value: prefix ? `${prefix}.*` : exact,
    });
  }
  for (const { name, exact } of match.query ?? []) {
    has.push({ type: "query", key: name, ...(exact ? { value: exact } : {}) });
  }
  return { source, ...(has.length ? { has } : {}) };
}

/**
 * The trial's vercel.json. `branch` is what it deploys: Vercel gives a CLI
 * deployment no Git variables, and the launcher migrates a production
 * database only from the branch CLOUD_PRODUCTION_BRANCH names.
 */
export function render(
  branch = "main",
  cloud = read("../../../vercel.json"),
  urlmap = read("./urlmap.json"),
) {
  const [platform, ...cells] = urlmap.cells;
  const server = (cell) => ({
    root: ".",
    entrypoint: DOCKERFILE,
    command: ["cell", cell.id],
    functions: { [DOCKERFILE]: { regions: [cell.region] } },
  });
  const services = { [platform.service]: server(platform) };
  for (const cell of cells) {
    services[cell.service] = {
      ...server(cell),
      // A cell reaches /_cp over the project's internal network only: no
      // rewrite below names it.
      bindings: [
        {
          type: "service",
          service: platform.service,
          format: "url",
          env: `CELL_${cell.id.toUpperCase()}_NEXTGEN_CELL_PLATFORM_URL`,
        },
      ],
    };
  }

  const migrate = urlmap.cells.map(({ id }) => `${LAUNCHER} cell ${id} migrate`).join(" && ");
  const { database, console } = cloud.services;
  const seeding = "node_modules/.bin/turbo run seed --filter=@zitadel/cloud";
  const embedded = " CONSOLE_ADDON=../cloud-console";
  for (const [text, part] of [
    [database.buildCommand, seeding],
    [console.buildCommand, embedded],
  ]) {
    if (!text.includes(part)) throw new Error(`vercel.json no longer holds "${part}"`);
  }
  const build = "node_modules/.bin/turbo run build --filter=@zitadel/cloud";
  const seed = `${LAUNCHER} cell ${platform.id} seed`;
  const quoted = `'${branch.replaceAll("'", `'\\''`)}'`;
  services.database = {
    ...database,
    buildCommand: `export VERCEL_GIT_COMMIT_REF=${quoted} && ${database.buildCommand.replace(
      seeding,
      () => `${build} && ${migrate} && ${seed}`,
    )}`,
    functions: { "cmd/cloud-database/main.go": { regions: [platform.region] } },
  };
  // The hosted cloud's console add-on calls services the trial does not run.
  services.console = { ...console, buildCommand: console.buildCommand.replace(embedded, "") };

  const rewrites = [];
  for (const cell of cells) {
    for (const path of Object.keys(CRONS)) {
      rewrites.push({
        source: path,
        has: [{ type: "query", key: "cell", value: cell.id }],
        destination: { service: cell.service },
      });
    }
  }
  for (const rule of urlmap.route_rules) {
    // The cells' own calls: without a rewrite nothing outside reaches them.
    if (rule.abort_status) continue;
    for (const match of rule.match_rules) {
      rewrites.push({ ...condition(match), destination: { service: rule.service } });
    }
  }
  for (const rewrite of cloud.rewrites) {
    const service = { server: platform.service, console: "console" }[rewrite.destination.service];
    if (service) rewrites.push({ ...rewrite, destination: { service } });
  }

  return {
    $schema: cloud.$schema,
    services,
    headers: cloud.headers,
    redirects: cloud.redirects.filter(({ destination }) => destination.startsWith("/console")),
    rewrites,
    crons: urlmap.cells.flatMap(({ id }, i) =>
      Object.entries(CRONS).map(([path, schedule]) => ({
        path: i === 0 ? path : `${path}?cell=${id}`,
        schedule,
      })),
    ),
    regions: [platform.region],
    git: { deploymentEnabled: false },
  };
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  process.stdout.write(`${JSON.stringify(render(), null, 2)}\n`);
}
