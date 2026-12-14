import { describe, expect, it } from "vitest";

import { baseHostStyles } from "../../styles/index.js";

import { accountBaseStyles } from "./base.js";

describe("accountBaseStyles", () => {
  it("starts with the host styles every component shares", () => {
    expect(accountBaseStyles[0]).toBe(baseHostStyles);
  });

  it("styles the title of an account section", () => {
    const css = accountBaseStyles.map((style) => style.cssText).join("\n");

    expect(css).toContain(".title");
    expect(css).toContain(":host");
  });
});
