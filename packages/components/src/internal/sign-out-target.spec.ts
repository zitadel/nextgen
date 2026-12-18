import { afterEach, describe, expect, it, vi } from "vitest";
import { isHttpUrl } from "./sign-out-target.js";

describe("isHttpUrl", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it.for([
    ["/bye", true],
    ["https://example.com/bye", true],
    ["javascript:alert(1)", false],
    ["http://", false],
  ] as const)("answers %s with %s", ([target, expected]) => {
    expect(isHttpUrl(target)).toBe(expected);
  });

  it("works in a browser that has no URL.canParse", () => {
    vi.stubGlobal(
      "URL",
      class extends URL {
        static canParse = undefined;
      },
    );

    expect(isHttpUrl("/bye")).toBe(true);
  });
});
