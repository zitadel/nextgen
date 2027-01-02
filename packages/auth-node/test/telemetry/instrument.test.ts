import type { Attributes, MeterProvider, TracerProvider } from "@opentelemetry/api";

import { createServices } from "../../src/port/port.ts";
import { observe } from "../../src/telemetry/channel.ts";
import { instrument } from "../../src/telemetry/instrument.ts";
import { ZitadelAuthError } from "../../src/failure/failure.ts";

function recording() {
  const spans: { name: string; attributes: Attributes; status?: unknown }[] = [];
  const counts: { name: string; attributes: Attributes }[] = [];
  const tracerProvider = {
    getTracer: () => ({
      startSpan: (name: string) => {
        const span: (typeof spans)[number] = { name, attributes: {} };
        return {
          setAttributes: (values: Attributes) => Object.assign(span.attributes, values),
          setStatus: (status: unknown) => {
            span.status = status;
          },
          end: () => spans.push(span),
        };
      },
    }),
  } as unknown as TracerProvider;
  const instrumentOf = (name: string) => ({
    add: (_value: number, attributes: Attributes) => counts.push({ name, attributes }),
    record: (_value: number, attributes: Attributes) => counts.push({ name, attributes }),
  });
  const meterProvider = {
    getMeter: () => ({ createCounter: instrumentOf, createHistogram: instrumentOf }),
  } as unknown as MeterProvider;
  return { spans, counts, tracerProvider, meterProvider };
}

describe("instrument", () => {
  it("records a span and its metrics for each operation", async () => {
    const { spans, counts, ...providers } = recording();
    using _telemetry = instrument(providers);
    await observe("zitadel.token.request", {}, async (attributes) => {
      attributes["zitadel.grant.type"] = "client_credentials";
    });
    expect(spans).toEqual([
      { name: "zitadel.token.request", attributes: { "zitadel.grant.type": "client_credentials" } },
    ]);
    expect(counts.map((one) => one.name)).toEqual([
      "zitadel.auth.duration",
      "zitadel.auth.token.requests",
    ]);
  });

  it("records the code of a failure and no text of it", async () => {
    const { spans, counts: _, ...providers } = recording();
    using _telemetry = instrument(providers);
    const work = observe("zitadel.keys.fetch", {}, () =>
      Promise.reject(new ZitadelAuthError("server_unavailable", {})),
    );
    await expect(work).rejects.toThrow("server_unavailable");
    expect(spans[0]).toMatchObject({
      attributes: { "zitadel.error.code": "server_unavailable" },
      status: { message: "server_unavailable" },
    });
  });

  it("counts cache lookups and repeated proofs until it is disposed", async () => {
    const { spans: _, counts, ...providers } = recording();
    const telemetry = instrument(providers);
    const { cache } = createServices();
    await cache.get("zitadel:token:x");
    await cache.addIfAbsent("zitadel:replay:webhook:x", 60);
    await cache.addIfAbsent("zitadel:replay:webhook:x", 60);
    const quota = { owner: "alice", limit: 1 };
    await cache.addWithinLimit("zitadel:replay:dpop:x", 60, quota);
    await cache.addWithinLimit("zitadel:replay:dpop:x", 60, quota);
    await cache.addWithinLimit("zitadel:replay:dpop:y", 60, quota);
    telemetry[Symbol.dispose]();
    await cache.get("zitadel:token:x");
    expect(counts).toEqual([
      {
        name: "zitadel.auth.cache.lookups",
        attributes: { "zitadel.cache.kind": "token", "zitadel.cache.result": "miss" },
      },
      {
        name: "zitadel.auth.proofs.repeated",
        attributes: { "zitadel.proof.kind": "webhook" },
      },
      {
        name: "zitadel.auth.proofs.repeated",
        attributes: { "zitadel.proof.kind": "dpop" },
      },
    ]);
  });
});
