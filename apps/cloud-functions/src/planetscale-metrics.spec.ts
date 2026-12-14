import { describe, expect, it, vi } from "vitest";

import {
  discover,
  type PlanetScaleMetricsConfig,
  parsePrometheus,
  planetScaleMetricsFromEnv,
  runPlanetScaleMetrics,
  SELECTED,
  scrapeUrl,
  toOtlpMetrics,
} from "./planetscale-metrics";

const OTLP_URL = "https://otlp.example/v1/metrics";

const CONFIG: PlanetScaleMetricsConfig = {
  organization: "acme",
  credentials: "id:secret",
  otlp: {
    url: OTLP_URL,
    headers: { authorization: "Bearer token", "x-axiom-metrics-dataset": "planetscale-metrics" },
  },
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

describe("planetScaleMetricsFromEnv", () => {
  const env = {
    PLANETSCALE_ORG: "acme",
    PLANETSCALE_SERVICE_TOKEN_ID: "id",
    PLANETSCALE_SERVICE_TOKEN: "secret",
    PLANETSCALE_METRICS_OTLP_ENDPOINT: OTLP_URL,
    PLANETSCALE_METRICS_OTLP_HEADERS:
      "Authorization=Bearer%20token,X-Axiom-Metrics-Dataset=planetscale-metrics",
    VERCEL_ENV: "production",
  };

  it("reads the organization, the token and the OTLP endpoint", () => {
    expect(planetScaleMetricsFromEnv(env)).toEqual(CONFIG);
  });

  it.each([
    "PLANETSCALE_ORG",
    "PLANETSCALE_SERVICE_TOKEN_ID",
    "PLANETSCALE_SERVICE_TOKEN",
    "PLANETSCALE_METRICS_OTLP_ENDPOINT",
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

describe("toOtlpMetrics", () => {
  it("makes one metric per series name, a point per sample, counters as counters", () => {
    const metrics = toOtlpMetrics(parsePrometheus(EXPOSITION, wanted), 7n);

    expect(metrics).toEqual([
      {
        name: "planetscale_pods_cpu_util_percentages",
        unit: "%",
        kind: "gauge",
        points: [
          {
            attributes: { planetscale_pod: "pg-0", planetscale_role: "primary" },
            timeUnixNano: 7n,
            value: 12.5,
          },
          {
            attributes: { planetscale_pod: "pg-1", planetscale_role: "replica" },
            timeUnixNano: 7n,
            value: 3,
          },
        ],
      },
      {
        name: "planetscale_postgres_replica_lag_seconds",
        unit: "s",
        kind: "gauge",
        points: [{ attributes: { planetscale_pod: "pg-1" }, timeUnixNano: 7n, value: 0.25 }],
      },
      {
        name: "planetscale_postgres_database_xact_commit_total",
        unit: undefined,
        kind: "counter",
        points: [
          { attributes: { planetscale_database_name: "zitadel" }, timeUnixNano: 7n, value: 1100 },
        ],
      },
    ]);
  });
});

describe("runPlanetScaleMetrics", () => {
  function fetcher(scrape: () => Response) {
    return vi.fn(async (input: string | URL | Request, _init?: RequestInit) => {
      const url = String(input);
      if (url.startsWith("https://api.planetscale.com/")) return Response.json(DISCOVERY);
      if (url.startsWith("https://metrics.planetscale.example/")) return scrape();
      return new Response(null, { status: 200 });
    });
  }

  it("scrapes each branch and sends one OTLP request with the backend's headers", async () => {
    const fetch = fetcher(() => new Response(EXPOSITION));

    const result = await runPlanetScaleMetrics(CONFIG, {
      fetch: fetch as unknown as typeof globalThis.fetch,
      now: () => new Date(0),
    });

    expect(result).toEqual({ branches: 1, scraped: 1, metrics: 4, failures: [] });
    const sent = fetch.mock.calls.filter(([url]) => String(url) === OTLP_URL);
    expect(sent).toHaveLength(1);
    const headers = new Headers(sent[0]?.[1]?.headers);
    expect(headers.get("content-type")).toBe("application/x-protobuf");
    expect(headers.get("x-axiom-metrics-dataset")).toBe("planetscale-metrics");
    expect(headers.get("authorization")).toBe("Bearer token");
  });

  it("names a branch that fails without its signed URL, and sends nothing", async () => {
    const fetch = fetcher(() => new Response("gone", { status: 404 }));

    const result = await runPlanetScaleMetrics(CONFIG, {
      fetch: fetch as unknown as typeof globalThis.fetch,
      now: () => new Date(0),
    });

    expect(result.failures).toEqual(["production/main: scrape answered 404"]);
    expect(result.failures.join()).not.toContain("signed");
    expect(fetch.mock.calls.some(([url]) => String(url) === OTLP_URL)).toBe(false);
  });
});
