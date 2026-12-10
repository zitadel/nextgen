/**
 * PlanetScale's database metrics in Sentry: a Vercel Cron, once a minute
 * (`app/cloud/cron/planetscale-metrics`), asks PlanetScale's service
 * discovery for every branch's Prometheus endpoint, scrapes each one, and
 * sends the series {@link SELECTED} names to Sentry Metrics as one envelope
 * per branch.
 *
 * PlanetScale serves Prometheus, which Sentry does not read, and Sentry takes
 * no OTLP metrics, so this job stands where a Prometheus server would. Gauges
 * go as they are. Counters go as what they grew by since the last scrape,
 * which the runtime cache keeps per branch: the first scrape of a series, and
 * one after the cache lost it, sends nothing for it.
 *
 * Discovery runs on every scrape: the targets it returns carry a signature
 * that expires after a day. The service token only lists endpoints
 * (`read_metrics_endpoints`); the scrape itself needs nothing but the signed
 * URL, which never reaches a log.
 */

import { parseDsn, type SentryProject } from "./sentry-relay";

/** PlanetScale's API. */
export const PLANETSCALE_API = "https://api.planetscale.com/v1";

/** How the job reads a series, and the unit Sentry shows it in. */
interface Selection {
  kind: "gauge" | "counter";
  unit?: "second" | "byte" | "percent";
}

/**
 * The series sent, out of the ~50 PlanetScale Postgres exposes
 * (planetscale.com/docs/postgres/monitoring/prometheus-metrics-postgres):
 * replication, connections and pools, locks, WAL archiving, CPU, memory,
 * storage, commits, connection errors and restarts. Everything else is
 * dropped before it is sent.
 */
export const SELECTED: Readonly<Record<string, Selection>> = {
  planetscale_postgres_replica_lag_seconds: { kind: "gauge", unit: "second" },
  planetscale_postgres_connection_state: { kind: "gauge" },
  planetscale_postgres_settings_max_connections: { kind: "gauge" },
  planetscale_postgres_locks: { kind: "gauge" },
  planetscale_postgres_wal_archiver_lag_bytes: { kind: "gauge", unit: "byte" },
  planetscale_postgres_replication_slots_lost: { kind: "gauge" },
  planetscale_pgbouncer_current_client_connections: { kind: "gauge" },
  planetscale_pgbouncer_pools_client_maxwait_seconds: { kind: "gauge", unit: "second" },
  planetscale_edge_postgres_active_connections: { kind: "gauge" },
  planetscale_pods_cpu_util_percentages: { kind: "gauge", unit: "percent" },
  planetscale_pods_mem_util_percentages: { kind: "gauge", unit: "percent" },
  planetscale_volume_available_bytes: { kind: "gauge", unit: "byte" },
  planetscale_volume_capacity_bytes: { kind: "gauge", unit: "byte" },
  planetscale_postgres_database_xact_commit_total: { kind: "counter" },
  planetscale_edge_postgres_connection_errors_total: { kind: "counter" },
  planetscale_pods_container_status_restarts_total: { kind: "counter" },
};

/** What the job needs to run, from the deployment's environment. */
export interface PlanetScaleMetricsConfig {
  /** The PlanetScale organization whose branches are scraped. */
  organization: string;
  /** `<service token id>:<service token>`. */
  credentials: string;
  /** The Sentry project the metrics go to. */
  sentry: SentryProject;
  /** Sentry's environment for the metrics: the deployment's. */
  environment: string;
}

/**
 * The job's configuration, or `undefined` while any part is missing:
 * `PLANETSCALE_ORG`, `PLANETSCALE_SERVICE_TOKEN_ID` and
 * `PLANETSCALE_SERVICE_TOKEN` (the names `pscale` reads), and the server's
 * `SENTRY_DSN`, since the databases are the server's.
 */
export function planetScaleMetricsFromEnv(
  env: Record<string, string | undefined>,
): PlanetScaleMetricsConfig | undefined {
  const organization = env.PLANETSCALE_ORG?.trim();
  const id = env.PLANETSCALE_SERVICE_TOKEN_ID?.trim();
  const token = env.PLANETSCALE_SERVICE_TOKEN?.trim();
  const sentry = parseDsn(env.SENTRY_DSN);
  if (!organization || !id || !token || !sentry) return undefined;
  return {
    organization,
    credentials: `${id}:${token}`,
    sentry,
    environment: env.VERCEL_ENV || "development",
  };
}

/** One branch's endpoint, as discovery names it. */
export interface Target {
  /** The signed URL to scrape. Never log it. */
  url: string;
  /** The branch's attributes: `planetscale.database`, `planetscale.branch` and the like. */
  labels: Record<string, string>;
}

/** One entry of a Prometheus HTTP SD answer. */
interface TargetGroup {
  targets?: unknown;
  labels?: unknown;
}

/**
 * Every branch's endpoint, from PlanetScale's Prometheus HTTP service
 * discovery. Prometheus builds the scrape URL from a target and its
 * `__scheme__`, `__metrics_path__` and `__param_*` labels; so does this.
 */
export async function discover(
  config: PlanetScaleMetricsConfig,
  fetcher: typeof fetch,
): Promise<Target[]> {
  const url = `${PLANETSCALE_API}/organizations/${encodeURIComponent(config.organization)}/metrics`;
  const response = await fetcher(url, {
    headers: { authorization: `token ${config.credentials}`, accept: "application/json" },
    signal: AbortSignal.timeout(10_000),
  });
  if (!response.ok) {
    throw new Error(`PlanetScale discovery answered ${response.status}`);
  }
  const groups = (await response.json()) as unknown;
  if (!Array.isArray(groups)) throw new Error("PlanetScale discovery answered no list");

  const found: Target[] = [];
  for (const group of groups as TargetGroup[]) {
    const labels = stringRecord(group.labels);
    const targets = Array.isArray(group.targets) ? group.targets : [];
    for (const target of targets) {
      if (typeof target !== "string" || !target) continue;
      found.push({ url: scrapeUrl(target, labels), labels: visibleLabels(labels) });
    }
  }
  return found;
}

function stringRecord(value: unknown): Record<string, string> {
  const record: Record<string, string> = {};
  if (!value || typeof value !== "object") return record;
  for (const [key, item] of Object.entries(value)) {
    if (typeof item === "string") record[key] = item;
  }
  return record;
}

/** The URL Prometheus would scrape for `target` with `labels`. */
export function scrapeUrl(target: string, labels: Record<string, string>): string {
  // PlanetScale's endpoints are signed, so HTTPS unless discovery says otherwise.
  const scheme = labels.__scheme__ ?? "https";
  const path = labels.__metrics_path__ ?? "/metrics";
  const url = new URL(`${scheme}://${target}`);
  url.pathname = path;
  for (const [key, value] of Object.entries(labels)) {
    if (key.startsWith("__param_")) url.searchParams.set(key.slice("__param_".length), value);
  }
  return url.toString();
}

/**
 * The names discovery's labels take as attributes: a series' own
 * `planetscale_database_name` names the Postgres database inside the branch,
 * so the branch's names move out of its way.
 */
const TARGET_ATTRIBUTES: Readonly<Record<string, string>> = {
  planetscale_organization_name: "planetscale.organization",
  planetscale_database_name: "planetscale.database",
  planetscale_branch_name: "planetscale.branch",
};

/**
 * Discovery's labels as the attributes every series of the branch carries,
 * without Prometheus' own (`__…`), which hold the signature.
 */
function visibleLabels(labels: Record<string, string>): Record<string, string> {
  return Object.fromEntries(
    Object.entries(labels)
      .filter(([key]) => !key.startsWith("__"))
      .map(([key, value]) => [TARGET_ATTRIBUTES[key] ?? key, value]),
  );
}

/** One sample of the Prometheus text format. */
export interface Sample {
  name: string;
  labels: Record<string, string>;
  value: number;
}

/**
 * The samples of a Prometheus text exposition whose name `wanted` takes;
 * comments, other series, and lines it cannot read are skipped.
 */
export function parsePrometheus(text: string, wanted: (name: string) => boolean): Sample[] {
  const samples: Sample[] = [];
  for (const raw of text.split("\n")) {
    const line = raw.trim();
    if (!line || line.startsWith("#")) continue;
    const nameEnd = line.search(/[{\s]/);
    if (nameEnd <= 0) continue;
    const name = line.slice(0, nameEnd);
    if (!wanted(name)) continue;

    let rest = line.slice(nameEnd);
    let labels: Record<string, string> = {};
    if (rest.startsWith("{")) {
      const parsed = parseLabels(rest);
      if (!parsed) continue;
      labels = parsed.labels;
      rest = rest.slice(parsed.length);
    }
    const value = parseValue(rest.trim().split(/\s+/)[0] ?? "");
    if (value === undefined) continue;
    samples.push({ name, labels, value });
  }
  return samples;
}

/** `{a="1",b="x\"y"}` at the start of `text`, and how many characters it took. */
function parseLabels(text: string): { labels: Record<string, string>; length: number } | undefined {
  const labels: Record<string, string> = {};
  let i = 1;
  while (i < text.length) {
    while (text[i] === " " || text[i] === ",") i++;
    if (text[i] === "}") return { labels, length: i + 1 };
    const eq = text.indexOf("=", i);
    if (eq < 0 || text[eq + 1] !== '"') return undefined;
    const key = text.slice(i, eq).trim();
    let value = "";
    let j = eq + 2;
    for (; j < text.length && text[j] !== '"'; j++) {
      if (text[j] === "\\" && j + 1 < text.length) {
        j++;
        value += text[j] === "n" ? "\n" : text[j];
      } else {
        value += text[j];
      }
    }
    if (j >= text.length) return undefined;
    labels[key] = value;
    i = j + 1;
  }
  return undefined;
}

function parseValue(text: string): number | undefined {
  if (text === "NaN" || text === "") return undefined;
  if (text === "+Inf" || text === "-Inf") return undefined;
  const value = Number(text);
  return Number.isFinite(value) ? value : undefined;
}

/** A series' identity: its name and labels, in a stable order. */
export function seriesKey(sample: Pick<Sample, "name" | "labels">): string {
  const labels = Object.entries(sample.labels)
    .sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0))
    .map(([key, value]) => `${key}=${JSON.stringify(value)}`);
  return `${sample.name}{${labels.join(",")}}`;
}

/** One metric as Sentry's `trace_metric` envelope item carries it. */
export interface SentryMetric {
  timestamp: number;
  trace_id: string;
  type: "gauge" | "counter";
  name: string;
  value: number;
  unit?: string;
  attributes: Record<string, { value: string; type: "string" }>;
}

/** Counter values from the last scrape, by series. */
export type CounterValues = Record<string, number>;

/**
 * The metrics one scrape sends, and the counter values the next one compares
 * against. A counter that went down was reset, so it grew by its whole value.
 */
export function toMetrics(
  samples: Sample[],
  target: Target,
  previous: CounterValues | null,
  context: { environment: string; timestamp: number; traceId: string },
): { metrics: SentryMetric[]; counters: CounterValues } {
  const metrics: SentryMetric[] = [];
  const counters: CounterValues = {};
  for (const sample of samples) {
    const selection = SELECTED[sample.name];
    if (!selection) continue;
    let value = sample.value;
    if (selection.kind === "counter") {
      const key = seriesKey(sample);
      counters[key] = sample.value;
      const before = previous?.[key];
      if (before === undefined) continue;
      value = sample.value >= before ? sample.value - before : sample.value;
      if (value === 0) continue;
    }
    metrics.push({
      timestamp: context.timestamp,
      trace_id: context.traceId,
      type: selection.kind,
      name: sample.name,
      value,
      ...(selection.unit ? { unit: selection.unit } : {}),
      attributes: attributes({
        ...sample.labels,
        ...target.labels,
        "sentry.environment": context.environment,
      }),
    });
  }
  return { metrics, counters };
}

function attributes(labels: Record<string, string>): SentryMetric["attributes"] {
  const result: SentryMetric["attributes"] = {};
  for (const [key, value] of Object.entries(labels)) {
    result[key] = { value, type: "string" };
  }
  return result;
}

/** Sentry's envelope for `metrics`. */
export function metricEnvelope(metrics: SentryMetric[], sentAt: Date): string {
  const payload = JSON.stringify({ items: metrics });
  const header = JSON.stringify({ sent_at: sentAt.toISOString() });
  const item = JSON.stringify({
    type: "trace_metric",
    item_count: metrics.length,
    content_type: "application/vnd.sentry.items.trace-metric+json",
  });
  return `${header}\n${item}\n${payload}\n`;
}

/** Keeps each branch's counter values from one run to the next. */
export interface CounterStore {
  get(branch: string): Promise<CounterValues | null>;
  set(branch: string, values: CounterValues): Promise<void>;
}

/** What one run did, for the cron's answer and logs. */
export interface RunResult {
  branches: number;
  scraped: number;
  metrics: number;
  failures: string[];
}

/** Sentry takes this many metrics per envelope from this job. */
const MAX_PER_ENVELOPE = 1000;

/**
 * One run: discover, scrape every branch at once, send each branch's metrics.
 * A branch that fails is named in `failures` (never by its signed URL) and
 * does not stop the others.
 */
export async function runPlanetScaleMetrics(
  config: PlanetScaleMetricsConfig,
  deps: { fetch: typeof fetch; store: CounterStore; now: () => Date },
): Promise<RunResult> {
  const targets = await discover(config, deps.fetch);
  const result: RunResult = { branches: targets.length, scraped: 0, metrics: 0, failures: [] };

  await Promise.all(
    targets.map(async (target) => {
      const branch = branchName(target);
      try {
        const response = await deps.fetch(target.url, {
          headers: { accept: "text/plain" },
          signal: AbortSignal.timeout(15_000),
        });
        if (!response.ok) throw new Error(`scrape answered ${response.status}`);
        const samples = parsePrometheus(await response.text(), (name) => name in SELECTED);
        result.scraped++;

        const now = deps.now();
        const previous = await deps.store.get(branch).catch(() => null);
        const { metrics, counters } = toMetrics(samples, target, previous, {
          environment: config.environment,
          timestamp: now.getTime() / 1000,
          traceId: randomTraceId(),
        });
        await deps.store.set(branch, counters).catch(() => undefined);

        for (let i = 0; i < metrics.length; i += MAX_PER_ENVELOPE) {
          await send(config.sentry, metrics.slice(i, i + MAX_PER_ENVELOPE), now, deps.fetch);
        }
        result.metrics += metrics.length;
      } catch (error) {
        result.failures.push(
          `${branch}: ${error instanceof Error ? error.message : String(error)}`,
        );
      }
    }),
  );
  return result;
}

/** `database/branch`, as discovery labels it. */
export function branchName(target: Target): string {
  const database = target.labels["planetscale.database"] ?? "unknown";
  const branch = target.labels["planetscale.branch"] ?? "unknown";
  return `${database}/${branch}`;
}

async function send(
  project: SentryProject,
  metrics: SentryMetric[],
  sentAt: Date,
  fetcher: typeof fetch,
): Promise<void> {
  const response = await fetcher(`https://${project.host}/api/${project.projectId}/envelope/`, {
    method: "POST",
    headers: {
      "content-type": "application/x-sentry-envelope",
      "x-sentry-auth": `Sentry sentry_version=7, sentry_key=${project.publicKey}, sentry_client=zitadel-cloud-functions/1`,
    },
    body: metricEnvelope(metrics, sentAt),
    signal: AbortSignal.timeout(10_000),
  });
  if (!response.ok) throw new Error(`Sentry answered ${response.status}`);
}

/** A trace id for one scrape: Sentry requires one on every metric. */
function randomTraceId(): string {
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  return Array.from(bytes, (byte) => byte.toString(16).padStart(2, "0")).join("");
}
