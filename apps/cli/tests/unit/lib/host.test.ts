import { describe, expect, it } from "vitest";

import { isLoopbackHost, sameLocalServer } from "@/lib/host";

describe("isLoopbackHost", () => {
  it.for([
    "localhost",
    "app.localhost",
    "foo.bar.localhost",
    "127.0.0.1",
    "127.1.2.3",
    "::1",
    "[::1]",
  ])("accepts %s", (host) => {
    expect(isLoopbackHost(host)).toBe(true);
  });

  it.for([
    "example.com",
    "10.0.0.1",
    "0.0.0.0",
    "*",
    "",
    "1270.0.0.1",
    "localhost.example.com",
    // Rarer spellings of this machine, refused on purpose as the server does:
    // an absolute name a resolver may look up in DNS, and an IPv4-mapped
    // address as a URL's hostname spells it.
    "localhost.",
    "[::ffff:7f00:1]",
  ])("rejects %s", (host) => {
    expect(isLoopbackHost(host)).toBe(false);
  });
});

describe("sameLocalServer", () => {
  it("treats localhost and the loopback addresses as one host", () => {
    expect(sameLocalServer("http://localhost:8080", "http://127.0.0.1:8080")).toBe(true);
    expect(sameLocalServer("http://[::1]:8080", "http://localhost:8080")).toBe(true);
  });

  it.each(["http://127.0.0.2:8080", "http://127.1.2.3:8080", "http://app.localhost:8080"])(
    "tells localhost from another loopback listener at %s",
    (other) => {
      expect(sameLocalServer("http://localhost:8080", other)).toBe(false);
    },
  );

  it("tells servers apart by port and protocol", () => {
    expect(sameLocalServer("http://localhost:8080", "http://localhost:8081")).toBe(false);
    expect(sameLocalServer("http://localhost:8080", "https://localhost:8080")).toBe(false);
  });

  it("is false for a different host or a value that is not a URL", () => {
    expect(sameLocalServer("http://localhost:8080", "http://example.com:8080")).toBe(false);
    expect(sameLocalServer("nope", "http://localhost:8080")).toBe(false);
  });
});
