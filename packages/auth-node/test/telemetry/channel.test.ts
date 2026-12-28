import { diagnostics, observe, publishLog, server } from "../../src/telemetry/channel.ts";

describe("publishLog", () => {
  it("publishes the level and the code only", () => {
    const lines: unknown[] = [];
    const channel = diagnostics()?.channel("zitadel:auth");
    const listen = (line: unknown) => lines.push(line);
    channel?.subscribe(listen);
    try {
      publishLog("warn", "server_unavailable");
    } finally {
      channel?.unsubscribe(listen);
    }
    expect(lines).toEqual([{ level: "warn", code: "server_unavailable" }]);
  });

  it("publishes nothing without a listener", () => {
    expect(() => publishLog("info", "permission_missing")).not.toThrow();
  });
});

describe("observe", () => {
  it("runs the work when nothing listens", async () => {
    await expect(observe("zitadel.none", { a: 1 }, async (seen) => seen.a)).resolves.toBe(1);
  });
});

describe("server", () => {
  it("names the host only", () => {
    expect(server("https://issuer.example.com/path?secret=1")).toEqual({
      "server.address": "issuer.example.com",
    });
    expect(server("nonsense")).toEqual({});
  });
});
