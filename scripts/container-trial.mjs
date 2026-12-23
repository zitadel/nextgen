#!/usr/bin/env node
/**
 * Compares Vercel's container runtime with its Go runtime on one preview.
 *
 * The trial's preview runs the same launcher binary as two services (repo-root
 * vercel.json): `server` in a container, which takes every request, and
 * `server-go` on the Go runtime, which takes a request that carries
 * `x-trial-runtime: go`. Each instance answers under /api/trial/ with what it
 * saw (apps/api/cmd/cloud-launcher/trial.go).
 *
 *   CLOUD_URL=https://cloud-abc-zitadel.vercel.app \
 *   VERCEL_AUTOMATION_BYPASS_SECRET=… node scripts/container-trial.mjs
 *
 * It takes about ten minutes, nearly all of it waiting for idle instances to be
 * stopped: a preview's container stops 30 seconds after its last request.
 */
import { appendFileSync } from "node:fs";
import { setTimeout as sleep } from "node:timers/promises";

const base = process.env.CLOUD_URL;
const secret = process.env.VERCEL_AUTOMATION_BYPASS_SECRET;
if (!base || !secret) {
  console.error("set CLOUD_URL and VERCEL_AUTOMATION_BYPASS_SECRET");
  process.exit(64);
}
const runtimes = ["container", "go"];
const coldRounds = 5;
const idleWait = 75_000;

async function get(runtime, path) {
  const headers = { "x-vercel-protection-bypass": secret };
  if (runtime === "go") headers["x-trial-runtime"] = "go";
  const began = performance.now();
  const res = await fetch(new URL(path, base), { headers, signal: AbortSignal.timeout(60_000) });
  const text = await res.text();
  const ms = Math.round(performance.now() - began);
  const answered = res.headers.get("x-trial-runtime");
  if (answered !== runtime) {
    throw new Error(`${path}: ${res.status} from ${answered ?? "another service"}, not ${runtime}`);
  }
  return {
    status: res.status,
    ms,
    instance: res.headers.get("x-trial-instance"),
    number: Number(res.headers.get("x-trial-request")),
    uptime: Number(res.headers.get("x-trial-uptime-ms")),
    body: path.startsWith("/api/trial/") ? JSON.parse(text) : undefined,
  };
}

const percentile = (values, p) =>
  values.toSorted((a, b) => a - b)[
    Math.min(values.length - 1, Math.floor((values.length * p) / 100))
  ];
const summarize = (values) => ({
  p50: percentile(values, 50),
  p95: percentile(values, 95),
  max: Math.max(...values),
});
const forBoth = async (run) =>
  Object.fromEntries(await Promise.all(runtimes.map(async (r) => [r, await run(r)])));

const result = {};
async function step(name, run) {
  console.log(`\n== ${name}`);
  result[name] = await run();
  console.log(JSON.stringify(result[name], null, 2));
}

await step("instance", () => forBoth(async (r) => (await get(r, "/api/trial/status")).body));

// Whether Vercel takes the instance's own spans and metrics.
await step("telemetry", () => forBoth(async (r) => (await get(r, "/api/trial/telemetry")).body));

// One request after another, the two runtimes in turn, so both see the same
// network. /readyz asks the database.
await step("latency", async () => {
  const seen = { container: [], go: [] };
  for (let i = 0; i < 100; i++) {
    for (const r of runtimes) {
      const answer = await get(r, "/readyz");
      if (answer.status !== 200) throw new Error(`/readyz answered ${answer.status} on ${r}`);
      seen[r].push(answer.ms);
    }
  }
  return { container: summarize(seen.container), go: summarize(seen.go) };
});

async function burst(runtime, count, path) {
  await get(runtime, "/api/trial/status");
  const answers = await Promise.all(Array.from({ length: count }, () => get(runtime, path)));
  const failed = answers.filter((a) => a.status !== 200).length;
  // An instance's first request also waited for the instance to start.
  const waited = answers.filter((a) => a.number === 1).map((a) => a.ms);
  return {
    instances: new Set(answers.map((a) => a.instance)).size,
    max_in_flight: Math.max(...answers.map((a) => a.body?.max_in_flight ?? 0)),
    failed,
    waited_for_a_start: waited.length,
    waited_p50: waited.length ? percentile(waited, 50) : undefined,
    ...summarize(answers.map((a) => a.ms)),
  };
}
for (const [name, count, path] of [
  ["burst of 24, 500 ms each", 24, "/api/trial/status?hold=500"],
  ["burst of 24 on the database", 24, "/readyz"],
  ["burst of 100, 500 ms each", 100, "/api/trial/status?hold=500"],
]) {
  await step(name, () => forBoth((r) => burst(r, count, path)));
  await sleep(2_000);
}

// Work the response did not wait for. Nobody calls the instance meanwhile, so
// a runtime that pauses it between requests shows as a gap.
for (const [seconds, wait] of [
  [15, 20],
  [45, 50],
]) {
  await step(`${seconds} s of work after the response`, async () => {
    await sleep(45_000);
    return forBoth(async (r) => {
      const started = await get(r, `/api/trial/after?seconds=${seconds}`);
      await sleep(wait * 1_000);
      const later = await get(r, "/api/trial/status");
      const same = later.instance === started.instance;
      return {
        response_ms: started.ms,
        same_instance: same,
        after: same ? later.body.after : undefined,
        heartbeat: same ? later.body.heartbeat : undefined,
      };
    });
  });
}

// The first request after the idle instances were stopped, against the next
// one on the same instance.
await step("start after idle", async () => {
  const rounds = { container: [], go: [] };
  for (let i = 0; i < coldRounds; i++) {
    await sleep(idleWait);
    await Promise.all(
      runtimes.map(async (r) => {
        const first = await get(r, "/readyz");
        const next = await get(r, "/readyz");
        rounds[r].push({
          first_ms: first.ms,
          next_ms: next.ms,
          new_instance: first.number === 1,
          uptime_at_request_ms: first.uptime,
        });
      }),
    );
  }
  return rounds;
});

const summary = `### Container runtime trial\n\n\`\`\`json\n${JSON.stringify(result, null, 1)}\n\`\`\`\n`;
if (process.env.GITHUB_STEP_SUMMARY) appendFileSync(process.env.GITHUB_STEP_SUMMARY, summary);
