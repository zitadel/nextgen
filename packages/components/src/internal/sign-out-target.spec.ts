import { describe, expect, it } from "vitest";
import { isHttpUrl } from "./sign-out-target.js";

describe("isHttpUrl", () => {
  it.for([
    ["/bye", true],
    ["https://example.com/bye", true],
    ["javascript:alert(1)", false],
    ["http://", false],
  ] as const)("answers %s with %s", ([target, expected]) => {
    expect(isHttpUrl(target)).toBe(expected);
  });

  it("works in a browser that has no URL.canParse", () => {
    const canParse = URL.canParse;
    Reflect.deleteProperty(URL, "canParse");

    try {
      expect(isHttpUrl("/bye")).toBe(true);
    } finally {
      Reflect.set(URL, "canParse", canParse);
    }
  });
});
