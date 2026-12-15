#!/usr/bin/env node
// Records the CI runner's CPU and memory use every 5 s and sends it to Axiom
// as OpenTelemetry gauges, beside turbo's run and task metrics. ci.yml starts
// it in the background before the install and stops it after the `ci` script:
//
//   node scripts/ci-host-metrics.mjs <pid-file>        record, until SIGTERM
//   node scripts/ci-host-metrics.mjs stop <pid-file>   stop it, wait for its last send
//
// The numbers say how busy the runner's cores are through a run, so the
// runner's size can be chosen from data (docs/design/build/turborepo.md).
//
// Reads AXIOM_CI_TOKEN (without it, it records nothing and exits) and
// GitHub's GITHUB_* and RUNNER_* variables for the resource attributes. It
// reads /proc, so it runs on Linux only. A failed send is logged and retried
// with the next batch; nothing here fails the job. Imports only Node built-ins.
import { readFileSync, writeFileSync } from "node:fs";
import { cpus } from "node:os";
import { setTimeout as sleep } from "node:timers/promises";

import { isDirectRun } from "./dev-process.mjs";

const ENDPOINT = "https://eu-central-1.aws.edge.axiom.co/v1/metrics";
// The dataset turbo's metrics go to (ci.yml): one ingest token covers both.
const DATASET = "ci-turbo-metrics";
const SAMPLE_MS = 5_000;
const SEND_MS = 30_000;
// Unsent points kept across failed sends: about an hour of samples.
const MAX_PENDING_POINTS = 720 * 10;
const SEND_TIMEOUT_MS = 10_000;
const STOP_WAIT_MS = 20_000;

// ---- /proc ----

/** The aggregate `cpu` line of /proc/stat, in clock ticks. */
export function parseStat(text) {
  const line = text.split("\n").find((l) => l.startsWith("cpu "));
  if (!line) throw new Error("/proc/stat has no aggregate cpu line");
  const [user, nice, system, idle, iowait = 0, irq = 0, softirq = 0, steal = 0] = line
    .trim()
    .split(/\s+/)
    .slice(1)
    .map(Number);
  // guest and guest_nice are already counted in user and nice.
  const total = user + nice + system + idle + iowait + irq + softirq + steal;
  return { total, idle, iowait, steal };
}

/** MemTotal and MemAvailable of /proc/meminfo, in bytes. */
export function parseMeminfo(text) {
  const kib = (key) => {
    const match = text.match(new RegExp(`^${key}:\\s+(\\d+) kB`, "m"));
    if (!match) throw new Error(`/proc/meminfo has no ${key}`);
    return Number(match[1]) * 1024;
  };
  return { total: kib("MemTotal"), available: kib("MemAvailable") };
}

/** The `some` line's total of a /proc/pressure file, in microseconds. */
export function parsePressure(text) {
  const match = text.match(/^some .*\btotal=(\d+)/m);
  return match ? Number(match[1]) : undefined;
}

/** The 1-minute load average and the runnable tasks of /proc/loadavg. */
export function parseLoadavg(text) {
  const [load1, , , procs] = text.trim().split(/\s+/);
  return { load1: Number(load1), running: Number(procs.split("/")[0]) };
}

function readProc(path) {
  try {
    return readFileSync(path, "utf8");
  } catch {
    return "";
  }
}

/** One reading of the counters that the gauges are differences of. */
export function readCounters(read = readProc, now = () => process.hrtime.bigint()) {
  return {
    at: now(),
    stat: parseStat(read("/proc/stat")),
    mem: parseMeminfo(read("/proc/meminfo")),
    load: parseLoadavg(read("/proc/loadavg")),
    cpuPressure: parsePressure(read("/proc/pressure/cpu")),
    memoryPressure: parsePressure(read("/proc/pressure/memory")),
    ioPressure: parsePressure(read("/proc/pressure/io")),
  };
}

const ratio = (part, whole) => (whole > 0 ? Math.min(1, Math.max(0, part / whole)) : 0);

/**
 * The gauges between two readings: each a [name, value] pair. Shares are 0–1.
 * cpu.utilization counts every tick that was neither idle nor waiting on I/O;
 * a pressure is the share of the interval in which at least one task waited
 * for that resource (Linux PSI, `some`).
 */
export function gauges(prev, cur) {
  const ticks = cur.stat.total - prev.stat.total;
  const micros = Number(cur.at - prev.at) / 1_000;
  const busy = ticks - (cur.stat.idle - prev.stat.idle) - (cur.stat.iowait - prev.stat.iowait);
  const out = [
    ["ci.host.cpu.utilization", ratio(busy, ticks)],
    ["ci.host.cpu.iowait", ratio(cur.stat.iowait - prev.stat.iowait, ticks)],
    ["ci.host.cpu.steal", ratio(cur.stat.steal - prev.stat.steal, ticks)],
    ["ci.host.memory.used", cur.mem.total - cur.mem.available],
    ["ci.host.memory.utilization", ratio(cur.mem.total - cur.mem.available, cur.mem.total)],
    ["ci.host.load.1m", cur.load.load1],
    ["ci.host.procs.running", cur.load.running],
  ];
  for (const [name, key] of [
    ["ci.host.cpu.pressure", "cpuPressure"],
    ["ci.host.memory.pressure", "memoryPressure"],
    ["ci.host.io.pressure", "ioPressure"],
  ]) {
    if (cur[key] !== undefined && prev[key] !== undefined) {
      out.push([name, ratio(cur[key] - prev[key], micros)]);
    }
  }
  return out;
}

const UNITS = {
  "ci.host.memory.used": "By",
  "ci.host.load.1m": "",
  "ci.host.procs.running": "{process}",
};

// ---- OTLP protobuf (opentelemetry/proto/collector/metrics/v1) ----
// Hand-written so the script needs no dependency: only the fields it sends.

function varint(n) {
  const bytes = [];
  let v = BigInt(n);
  while (v > 0x7fn) {
    bytes.push(Number((v & 0x7fn) | 0x80n));
    v >>= 7n;
  }
  bytes.push(Number(v));
  return Buffer.from(bytes);
}

const tag = (field, wire) => varint((field << 3) | wire);

function bytesField(field, buf) {
  return Buffer.concat([tag(field, 2), varint(buf.length), buf]);
}

const stringField = (field, s) => bytesField(field, Buffer.from(s, "utf8"));

function doubleField(field, value) {
  const buf = Buffer.alloc(8);
  buf.writeDoubleLE(value);
  return Buffer.concat([tag(field, 1), buf]);
}

function fixed64Field(field, value) {
  const buf = Buffer.alloc(8);
  buf.writeBigUInt64LE(BigInt(value));
  return Buffer.concat([tag(field, 1), buf]);
}

// KeyValue { key = 1; AnyValue value = 2 }, AnyValue { string_value = 1 }.
function keyValue(key, value) {
  return Buffer.concat([stringField(1, key), bytesField(2, stringField(1, String(value)))]);
}

/**
 * An ExportMetricsServiceRequest of one resource and one scope, with a Gauge
 * metric per name. points: [{ timeNanos (bigint), name, value }].
 */
export function encodeRequest(resource, points) {
  const byName = new Map();
  for (const point of points) {
    if (!byName.has(point.name)) byName.set(point.name, []);
    byName.get(point.name).push(point);
  }
  const metrics = [...byName].map(([name, series]) => {
    // NumberDataPoint { time_unix_nano = 3 (fixed64); as_double = 4 }.
    const dataPoints = series.map((p) =>
      bytesField(1, Buffer.concat([fixed64Field(3, p.timeNanos), doubleField(4, p.value)])),
    );
    // Metric { name = 1; unit = 3; gauge = 5 }, Gauge { data_points = 1 }.
    return bytesField(
      2,
      Buffer.concat([
        stringField(1, name),
        ...(UNITS[name] === "" ? [] : [stringField(3, UNITS[name] ?? "1")]),
        bytesField(5, Buffer.concat(dataPoints)),
      ]),
    );
  });
  // Resource { attributes = 1 }, ScopeMetrics { scope = 1; metrics = 2 },
  // ResourceMetrics { resource = 1; scope_metrics = 2 }.
  const resourceMsg = Buffer.concat(
    Object.entries(resource).map(([k, v]) => bytesField(1, keyValue(k, v))),
  );
  const scope = bytesField(1, stringField(1, "zitadel/ci-host-metrics"));
  const resourceMetrics = Buffer.concat([
    bytesField(1, resourceMsg),
    bytesField(2, Buffer.concat([scope, ...metrics])),
  ]);
  return bytesField(1, resourceMetrics);
}

// ---- recording ----

/** The run this job belongs to, from GitHub's variables. */
export function resourceAttributes(env = process.env, cpuCount = cpus().length) {
  const attrs = {
    "service.name": "ci-host-metrics",
    "build.host": "github-actions",
    "github.workflow": env.GITHUB_WORKFLOW,
    "github.job": env.GITHUB_JOB,
    "github.run_id": env.GITHUB_RUN_ID,
    "github.run_attempt": env.GITHUB_RUN_ATTEMPT,
    "github.event_name": env.GITHUB_EVENT_NAME,
    "runner.name": env.RUNNER_NAME,
    "runner.arch": env.RUNNER_ARCH,
    "host.cpu.count": cpuCount,
  };
  return Object.fromEntries(Object.entries(attrs).filter(([, v]) => v !== undefined && v !== ""));
}

async function send(token, resource, points, fetchImpl = fetch) {
  const res = await fetchImpl(ENDPOINT, {
    method: "POST",
    headers: {
      Authorization: `Bearer ${token}`,
      "Content-Type": "application/x-protobuf",
      "X-Axiom-Metrics-Dataset": DATASET,
    },
    body: encodeRequest(resource, points),
    signal: AbortSignal.timeout(SEND_TIMEOUT_MS),
  });
  if (!res.ok) throw new Error(`HTTP ${res.status}: ${(await res.text()).slice(0, 300)}`);
}

async function record(pidFile) {
  const token = process.env.AXIOM_CI_TOKEN;
  if (!token) {
    console.log("No AXIOM_CI_TOKEN: recording nothing.");
    return;
  }
  writeFileSync(pidFile, String(process.pid));
  const resource = resourceAttributes();
  const wallOffset = BigInt(Date.now()) * 1_000_000n - process.hrtime.bigint();
  let pending = [];
  let sent = 0;
  let prev = readCounters();
  let stopping = false;
  let wake;
  const stop = () => {
    stopping = true;
    wake?.();
  };
  process.on("SIGTERM", stop);
  process.on("SIGINT", stop);

  async function flush() {
    if (pending.length === 0) return;
    const batch = pending;
    pending = [];
    try {
      await send(token, resource, batch);
      sent += batch.length;
    } catch (error) {
      console.error(`Send failed, keeping ${batch.length} points: ${error.message}`);
      pending = [...batch, ...pending].slice(-MAX_PENDING_POINTS);
    }
  }

  let lastSend = Date.now();
  while (!stopping) {
    await new Promise((resolve) => {
      wake = resolve;
      setTimeout(resolve, SAMPLE_MS);
    });
    const cur = readCounters();
    const timeNanos = cur.at + wallOffset;
    for (const [name, value] of gauges(prev, cur)) pending.push({ timeNanos, name, value });
    prev = cur;
    if (Date.now() - lastSend >= SEND_MS) {
      lastSend = Date.now();
      await flush();
    }
  }
  await flush();
  console.log(`Sent ${sent} points to ${DATASET}; ${pending.length} unsent.`);
}

async function stopRecorder(pidFile) {
  let pid;
  try {
    pid = Number(readFileSync(pidFile, "utf8"));
  } catch {
    console.log("No recorder to stop.");
    return;
  }
  try {
    process.kill(pid, "SIGTERM");
  } catch {
    console.log(`Recorder ${pid} already stopped.`);
    return;
  }
  const deadline = Date.now() + STOP_WAIT_MS;
  while (Date.now() < deadline) {
    try {
      process.kill(pid, 0);
    } catch {
      return;
    }
    await sleep(200);
  }
  console.log(`Recorder ${pid} still sending after ${STOP_WAIT_MS / 1000} s; leaving it.`);
}

if (isDirectRun(import.meta.url)) {
  const [command, file] = process.argv.slice(2);
  const run = command === "stop" ? stopRecorder(file) : record(command);
  run.catch((error) => {
    // Never fail the job over its own telemetry.
    console.error(error);
  });
}
