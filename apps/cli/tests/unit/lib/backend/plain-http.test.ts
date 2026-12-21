import { describe, expect, it, vi } from "vitest";

import { sendsInClear } from "@/lib/backend";

describe("sendsInClear", () => {
  it.each([
    ["a server off this machine on plain HTTP", "http://zitadel.example:8080"],
    ["an address that starts as plain HTTP but is no URL", "http:"],
    ["a scheme with one slash", "http:/"],
    ["a scheme with no host", "http://"],
    ["the absolute name localhost.", "http://localhost.:9941"],
    ["an IPv4-mapped loopback address", "http://[::ffff:127.0.0.1]:9941"],
  ])("counts %s as plain HTTP off this machine", (_case, url) => {
    vi.stubEnv("ZITADEL_ALLOW_INSECURE_HTTP", "");

    expect(sendsInClear(url)).toBe(true);
  });

  it.each([
    ["HTTPS", "https://zitadel.example"],
    ["localhost", "http://localhost:9941"],
    ["a name under .localhost", "http://app.localhost:9941"],
    ["the IPv4 loopback block", "http://127.0.0.2:9941"],
    ["the IPv6 loopback address", "http://[::1]:9941"],
    ["a server that is not one", "mock"],
  ])("lets %s through", (_case, url) => {
    vi.stubEnv("ZITADEL_ALLOW_INSECURE_HTTP", "");

    expect(sendsInClear(url)).toBe(false);
  });

  it("lets plain HTTP through when ZITADEL_ALLOW_INSECURE_HTTP is 1", () => {
    vi.stubEnv("ZITADEL_ALLOW_INSECURE_HTTP", "1");

    expect(sendsInClear("http://zitadel.example:8080")).toBe(false);
  });

  it.each(["true", "yes", "0", " 1"])(
    "keeps the refusal on when ZITADEL_ALLOW_INSECURE_HTTP is %j rather than exactly 1",
    (value) => {
      vi.stubEnv("ZITADEL_ALLOW_INSECURE_HTTP", value);

      expect(sendsInClear("http://zitadel.example:8080")).toBe(true);
    },
  );
});
