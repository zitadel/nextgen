import { afterEach, describe, expect, it } from "vitest";

import { returnPathFromLocation } from "./return-path.js";

describe("returnPathFromLocation", () => {
  afterEach(() => {
    history.replaceState(null, "", "/");
  });

  it("reads the page's next query parameter", () => {
    history.replaceState(null, "", "/login?next=%2Fdashboard%3Ftab%3Droles");

    expect(returnPathFromLocation()).toBe("/dashboard?tab=roles");
  });

  it("refuses a next parameter that names another host", () => {
    history.replaceState(null, "", "/login?next=%2F%2Fevil.example");

    expect(returnPathFromLocation()).toBeUndefined();
  });

  it("is undefined when the page has no next parameter", () => {
    history.replaceState(null, "", "/login?flow=flow_123");

    expect(returnPathFromLocation()).toBeUndefined();
  });
});
