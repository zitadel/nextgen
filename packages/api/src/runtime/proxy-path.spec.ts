import { describe, expect, test } from "vitest";

import { DEFAULT_PROXY_PATH, parseProxyPath } from "./proxy-path";

describe("parseProxyPath", () => {
  test("returns a non-empty path unchanged", () => {
    expect(parseProxyPath("/__nextgen")).toBe("/__nextgen");
  });

  test("refuses an empty path with a message that names the default", () => {
    expect(() => parseProxyPath("")).toThrow(
      `proxyPath must not be empty; leave it out to use ${DEFAULT_PROXY_PATH}`,
    );
  });
});
