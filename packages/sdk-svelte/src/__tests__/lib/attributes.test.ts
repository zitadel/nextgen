import { afterEach, describe, expect, it, vi } from "vitest";

import { onClient, proxyPathAttr } from "../../lib/attributes";

describe("onClient", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("returns the value in a browser", () => {
    const value = { projectId: "p" };

    expect(onClient(value)).toBe(value);
  });
});

describe("proxyPathAttr", () => {
  it("writes an empty path as /", () => {
    expect(proxyPathAttr("")).toBe("/");
  });

  it("leaves other paths and an unset path alone", () => {
    expect(proxyPathAttr("/px")).toBe("/px");
    expect(proxyPathAttr(undefined)).toBeUndefined();
  });
});
