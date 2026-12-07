import { describe, expect, it } from "vitest";

import { bindableResource } from "./bindable.js";
import { defineResource } from "./define.js";

describe("bindableResource", () => {
  it("returns the same adapter for the same store on every call", () => {
    const factory = defineResource(async () => 1);
    const store = factory();
    expect(bindableResource(store)).toBe(bindableResource(store));
  });
});
