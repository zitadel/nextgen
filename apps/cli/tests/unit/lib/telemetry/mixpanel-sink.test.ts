import { createServer } from "node:http";
import type { AddressInfo } from "node:net";

import { init as initMixpanel } from "mixpanel";
import { describe, expect, vi } from "vitest";

import { identifiedProperties, MixpanelSink } from "@/lib/telemetry/mixpanel-sink";
import { it as fixtures } from "@tests/fixtures";

/**
 * A proxy that only listens for the CONNECT a client sends to reach an HTTPS host
 * through it, and says what the clients asked for. `HTTPS_PROXY` names it for the test.
 */
const it = fixtures.extend<{ proxy: { connects: string[] } }>({
  // biome-ignore lint/correctness/noEmptyPattern: Vitest requires a destructured first argument.
  async proxy({}, use) {
    const connects: string[] = [];
    const server = createServer();
    server.on("connect", (request, socket) => {
      connects.push(request.url ?? "");
      socket.destroy();
    });
    await new Promise<void>((listening) => {
      server.listen(0, "127.0.0.1", listening);
    });
    vi.stubEnv("HTTPS_PROXY", `http://127.0.0.1:${(server.address() as AddressInfo).port}`);
    await use({ connects });
    vi.unstubAllEnvs();
    await new Promise<void>((closed) => {
      server.close(() => {
        closed();
      });
    });
  },
});

describe("MixpanelSink behind a proxy", () => {
  it("makes its client and sends through the proxy HTTPS_PROXY names", async ({ proxy }) => {
    const sink = MixpanelSink.connect({
      env: { ZITADEL_TELEMETRY_ENV: "production" },
      token: "a-token",
      distinctId: "an-install",
      debug: false,
    });
    sink?.track("cli_command_started", { command: "status" });
    await sink?.flush(3000);

    expect(sink).toBeDefined();
    expect(proxy.connects).toHaveLength(1);
  });
});

describe("identifiedProperties", () => {
  it("keys a signed-in event by the hashed user id, with the install id as its device", () => {
    expect(
      identifiedProperties({ distinct_id: "install-1", user_hash: "abc", command: "status" }),
    ).toEqual({
      distinct_id: "abc",
      command: "status",
      $device_id: "install-1",
      $user_id: "abc",
    });
  });

  it("sends no user id for an event from a run without a sign-in", () => {
    expect(identifiedProperties({ distinct_id: "install-1" })).toEqual({
      distinct_id: "install-1",
      $device_id: "install-1",
    });
  });
});

/**
 * A local HTTP server that keeps the query of each request it gets. The Mixpanel client sends each
 * event as a base64 `data` parameter, so a test reads back exactly what the sink sent.
 */
const tracking = fixtures.extend<{ collector: { queries: URLSearchParams[]; port: number } }>({
  // biome-ignore lint/correctness/noEmptyPattern: Vitest requires a destructured first argument.
  async collector({}, use) {
    const queries: URLSearchParams[] = [];
    const server = createServer((request, response) => {
      queries.push(new URL(request.url ?? "/", "http://127.0.0.1").searchParams);
      response.end("1");
    });
    await new Promise<void>((listening) => {
      server.listen(0, "127.0.0.1", listening);
    });
    await use({ queries, port: (server.address() as AddressInfo).port });
    server.closeAllConnections();
    await new Promise<void>((closed) => {
      server.close(() => {
        closed();
      });
    });
  },
});

describe("MixpanelSink.track", () => {
  tracking(
    "sends a signed-in event keyed by the hash, with the install id as its device",
    async ({ collector }) => {
      const sink = MixpanelSink.connect({
        env: {},
        token: "a-token",
        distinctId: "an-install",
        debug: false,
        init: (token) => {
          const config = {
            host: `127.0.0.1:${collector.port}`,
            path: "/track",
            protocol: "http",
            keepAlive: false,
            geolocate: false,
          };
          return initMixpanel(token, config);
        },
      });
      sink?.track("cli_command_completed", {
        distinct_id: "an-install",
        user_hash: "abc",
        command: "status",
      });
      await sink?.flush(3000);

      const sent = JSON.parse(
        Buffer.from(collector.queries[0]?.get("data") ?? "", "base64").toString("utf8"),
      );

      expect(sent.properties).toMatchObject({
        distinct_id: "abc",
        $device_id: "an-install",
        $user_id: "abc",
      });
    },
  );
});
