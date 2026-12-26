import { observe, server } from "../../src/telemetry/channel.ts";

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
