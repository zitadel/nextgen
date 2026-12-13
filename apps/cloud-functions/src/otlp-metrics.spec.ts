import { describe, expect, it } from "vitest";

import { encodeMetricsRequest, otlpEndpointFromEnv } from "./otlp-metrics";

/**
 * The request below as opentelemetry-proto's Go types encode it, checked by
 * decoding it with them: a resource with two attributes, a gauge with one
 * labelled point, and a cumulative monotonic sum.
 */
const GOLDEN =
  "0a8b020a3d0a1d0a0c736572766963652e6e616d65120d0a0b706c616e65747363616c650a1c0a12706c616e65747363616c652e6272616e636812060a046d61696e12c9010a1d0a1b7a69746164656c2e706c616e65747363616c652d6d657472696373125b0a25706c616e65747363616c655f706f64735f6370755f7574696c5f70657263656e74616765731a01252a2f0a2d190080794ef2f57f182100000000000029403a190a0f706c616e65747363616c655f706f6412060a0470672d30124b0a2f706c616e65747363616c655f706f7374677265735f64617461626173655f786163745f636f6d6d69745f746f74616c3a180a12190080794ef2f57f1821000000000030914010021801";

describe("encodeMetricsRequest", () => {
  it("writes an ExportMetricsServiceRequest", () => {
    const bytes = encodeMetricsRequest(
      [
        {
          attributes: { "service.name": "planetscale", "planetscale.branch": "main" },
          metrics: [
            {
              name: "planetscale_pods_cpu_util_percentages",
              unit: "%",
              kind: "gauge",
              points: [
                {
                  attributes: { planetscale_pod: "pg-0" },
                  timeUnixNano: 1765400000000000000n,
                  value: 12.5,
                },
              ],
            },
            {
              name: "planetscale_postgres_database_xact_commit_total",
              kind: "counter",
              points: [{ attributes: {}, timeUnixNano: 1765400000000000000n, value: 1100 }],
            },
          ],
        },
      ],
      "zitadel.planetscale-metrics",
    );

    expect(Buffer.from(bytes).toString("hex")).toBe(GOLDEN);
  });
});

describe("otlpEndpointFromEnv", () => {
  it("reads the URL and OTEL-style headers", () => {
    expect(
      otlpEndpointFromEnv(
        "https://eu-central-1.aws.edge.axiom.co/v1/metrics",
        "Authorization=Bearer%20xaat-1, X-Axiom-Metrics-Dataset=planetscale-metrics",
      ),
    ).toEqual({
      url: "https://eu-central-1.aws.edge.axiom.co/v1/metrics",
      headers: { authorization: "Bearer xaat-1", "x-axiom-metrics-dataset": "planetscale-metrics" },
    });
  });

  it.each([
    ["nothing", undefined],
    ["plain http", "http://otlp.example/v1/metrics"],
    ["not a URL", "otlp"],
  ])("refuses %s", (_, url) => {
    expect(otlpEndpointFromEnv(url, "")).toBeUndefined();
  });
});
