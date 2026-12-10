import { describe, expect, it, vi } from "vitest";

import {
  type CounterStore,
  type CounterValues,
  discover,
  metricEnvelope,
  type PlanetScaleMetricsConfig,
  parsePrometheus,
  planetScaleMetricsFromEnv,
  runPlanetScaleMetrics,
  SELECTED,
  scrapeUrl,
  type Target,
  toMetrics,
} from "./planetscale-metrics";
import { parseDsn, type SentryProject } from "./sentry-relay";

const DSN = "https://236d454c028bca24f1791c1bb894f37d@o919045.ingest.us.sentry.io/4512578674622464";

const CONFIG: PlanetScaleMetricsConfig = {
  organization: "acme",
  credentials: "id:secret",
  sentry: parseDsn(DSN) as SentryProject,
  environment: "production",
};

/** A discovery answer as Prometheus' HTTP SD reads it: one group per branch. */
const DISCOVERY = [
  {
    targets: ["metrics.planetscale.example"],
    labels: {
      __metrics_path__: "/metrics/branch/abc",
      __scheme__: "https",
      __param_sig: "signed",
      planetscale_organization_name: "acme",
      planetscale_database_name: "production",
      planetscale_branch_name: "main",
    },
  },
];

const EXPOSITION = `# HELP planetscale_pods_cpu_util_percentages CPU use.
# TYPE planetscale_pods_cpu_util_percentages gauge
planetscale_pods_cpu_util_percentages{planetscale_pod="pg-0",planetscale_role="primary"} 12.5
planetscale_pods_cpu_util_percentages{planetscale_pod="pg-1",planetscale_role="replica"} 3 1765400000000
planetscale_postgres_replica_lag_seconds{planetscale_pod="pg-1"} 0.25
planetscale_postgres_database_xact_commit_total{planetscale_database_name="zitadel"} 1100
planetscale_postgres_wal_size_bytes{planetscale_pod="pg-0"} 1024
planetscale_postgres_locks{planetscale_lock_mode="Access\\"Share"} NaN
`;

function wanted(name: string) {
  return name in SELECTED;
}

function target(): Target {
  return {
    url: "https://metrics.planetscale.example/metrics/branch/abc?sig=signed",
    labels: { "planetscale.database": "production", "planetscale.branch": "main" },
  };
}

const CONTEXT = { environment: "production", timestamp: 1765400000, traceId: "0".repeat(32) };

describe("planetScaleMetricsFromEnv", () => {
  const env = {
    PLANETSCALE_ORG: "acme",
    PLANETSCALE_SERVICE_TOKEN_ID: "id",
    PLANETSCALE_SERVICE_TOKEN: "secret",
    SENTRY_DSN: DSN,
    VERCEL_ENV: "production",
  };

  it("reads the organization, the token and the server's DSN", () => {
    expect(planetScaleMetricsFromEnv(env)).toEqual(CONFIG);
  });

  it.each([
    "PLANETSCALE_ORG",
    "PLANETSCALE_SERVICE_TOKEN_ID",
    "PLANETSCALE_SERVICE_TOKEN",
    "SENTRY_DSN",
  ])("is off without %s", (key) => {
    expect(planetScaleMetricsFromEnv({ ...env, [key]: "" })).toBeUndefined();
  });
});

describe("discover", () => {
  it("asks with the service token and builds each branch's signed URL", async () => {
    const fetch = vi.fn(async () => Response.json(DISCOVERY));

    const targets = await discover(CONFIG, fetch as unknown as typeof globalThis.fetch);

    const [url, init] = fetch.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe("https://api.planetscale.com/v1/organizations/acme/metrics");
    expect(new Headers(init.headers).get("authorization")).toBe("token id:secret");
    expect(targets).toEqual([
      {
        url: "https://metrics.planetscale.example/metrics/branch/abc?sig=signed",
        labels: {
          "planetscale.organization": "acme",
          "planetscale.database": "production",
          "planetscale.branch": "main",
        },
      },
    ]);
  });

  it("fails when PlanetScale refuses", async () => {
    const fetch = vi.fn(async () => new Response("no", { status: 403 }));

    await expect(discover(CONFIG, fetch as unknown as typeof globalThis.fetch)).rejects.toThrow(
      "PlanetScale discovery answered 403",
    );
  });
});

describe("scrapeUrl", () => {
  it("defaults to HTTPS and /metrics", () => {
    expect(scrapeUrl("host.example:9090", {})).toBe("https://host.example:9090/metrics");
  });
});

describe("parsePrometheus", () => {
  it("reads the wanted samples, their labels and values", () => {
    expect(parsePrometheus(EXPOSITION, wanted)).toEqual([
      {
        name: "planetscale_pods_cpu_util_percentages",
        labels: { planetscale_pod: "pg-0", planetscale_role: "primary" },
        value: 12.5,
      },
      {
        name: "planetscale_pods_cpu_util_percentages",
        labels: { planetscale_pod: "pg-1", planetscale_role: "replica" },
        value: 3,
      },
      {
        name: "planetscale_postgres_replica_lag_seconds",
        labels: { planetscale_pod: "pg-1" },
        value: 0.25,
      },
      {
        name: "planetscale_postgres_database_xact_commit_total",
        labels: { planetscale_database_name: "zitadel" },
        value: 1100,
      },
    ]);
  });

  it("reads escaped quotes in label values", () => {
    const [sample] = parsePrometheus('planetscale_postgres_locks{mode="a\\"b",x="c"} 2', wanted);

    expect(sample?.labels).toEqual({ mode: 'a"b', x: "c" });
  });
});

describe("toMetrics", () => {
  const samples = parsePrometheus(EXPOSITION, wanted);

  it("sends gauges as they are, with the branch's and the series' attributes", () => {
    const { metrics } = toMetrics(samples, target(), null, CONTEXT);

    expect(metrics[0]).toEqual({
      timestamp: 1765400000,
      trace_id: "0".repeat(32),
      type: "gauge",
      name: "planetscale_pods_cpu_util_percentages",
      value: 12.5,
      unit: "percent",
      attributes: {
        planetscale_pod: { value: "pg-0", type: "string" },
        planetscale_role: { value: "primary", type: "string" },
        "planetscale.database": { value: "production", type: "string" },
        "planetscale.branch": { value: "main", type: "string" },
        "sentry.environment": { value: "production", type: "string" },
      },
    });
  });

  it("sends no counter on a series' first scrape, but keeps its value", () => {
    const { metrics, counters } = toMetrics(samples, target(), null, CONTEXT);

    expect(metrics.map((metric) => metric.type)).not.toContain("counter");
    expect(counters).toEqual({
      'planetscale_postgres_database_xact_commit_total{planetscale_database_name="zitadel"}': 1100,
    });
  });

  it("sends what a counter grew by since the last scrape", () => {
    const { counters } = toMetrics(samples, target(), null, CONTEXT);
    const previous = Object.fromEntries(Object.keys(counters).map((key) => [key, 1000]));

    const { metrics } = toMetrics(samples, target(), previous, CONTEXT);

    expect(metrics.find((metric) => metric.type === "counter")).toMatchObject({
      name: "planetscale_postgres_database_xact_commit_total",
      value: 100,
    });
  });

  it("sends a reset counter's whole value", () => {
    const { counters } = toMetrics(samples, target(), null, CONTEXT);
    const previous = Object.fromEntries(Object.keys(counters).map((key) => [key, 5000]));

    const { metrics } = toMetrics(samples, target(), previous, CONTEXT);

    expect(metrics.find((metric) => metric.type === "counter")?.value).toBe(1100);
  });
});

describe("metricEnvelope", () => {
  it("is one trace_metric item holding every metric", () => {
    const { metrics } = toMetrics(parsePrometheus(EXPOSITION, wanted), target(), null, CONTEXT);

    const [header, item, payload] = metricEnvelope(metrics, new Date(0)).trimEnd().split("\n");

    expect(JSON.parse(header ?? "")).toEqual({ sent_at: "1970-01-01T00:00:00.000Z" });
    expect(JSON.parse(item ?? "")).toEqual({
      type: "trace_metric",
      item_count: 3,
      content_type: "application/vnd.sentry.items.trace-metric+json",
    });
    expect(JSON.parse(payload ?? "").items).toHaveLength(3);
  });
});

describe("runPlanetScaleMetrics", () => {
  function memoryStore(): CounterStore & { values: Map<string, CounterValues> } {
    const values = new Map<string, CounterValues>();
    return {
      values,
      get: async (branch) => values.get(branch) ?? null,
      set: async (branch, counters) => {
        values.set(branch, counters);
      },
    };
  }

  function fetcher(scrape: () => Response) {
    return vi.fn(async (input: string | URL | Request) => {
      const url = String(input);
      if (url.startsWith("https://api.planetscale.com/")) return Response.json(DISCOVERY);
      if (url.startsWith("https://metrics.planetscale.example/")) return scrape();
      return new Response("{}", { status: 200 });
    });
  }

  it("scrapes each branch and sends its metrics to the server's Sentry project", async () => {
    const fetch = fetcher(() => new Response(EXPOSITION));
    const store = memoryStore();

    const result = await runPlanetScaleMetrics(CONFIG, {
      fetch: fetch as unknown as typeof globalThis.fetch,
      store,
      now: () => new Date(0),
    });

    expect(result).toEqual({ branches: 1, scraped: 1, metrics: 3, failures: [] });
    const sent = fetch.mock.calls.find(([url]) => String(url).includes("ingest")) as unknown as [
      string,
      RequestInit,
    ];
    expect(sent[0]).toBe("https://o919045.ingest.us.sentry.io/api/4512578674622464/envelope/");
    expect(new Headers(sent[1].headers).get("x-sentry-auth")).toContain(
      "sentry_key=236d454c028bca24f1791c1bb894f37d",
    );
    expect(store.values.get("production/main")).toBeDefined();
  });

  it("names a branch that fails without its signed URL", async () => {
    const fetch = fetcher(() => new Response("gone", { status: 404 }));

    const result = await runPlanetScaleMetrics(CONFIG, {
      fetch: fetch as unknown as typeof globalThis.fetch,
      store: memoryStore(),
      now: () => new Date(0),
    });

    expect(result.failures).toEqual(["production/main: scrape answered 404"]);
    expect(result.failures.join()).not.toContain("signed");
  });
});
