import { ZitadelAttributes } from "../../src/telemetry/telemetry.ts";

describe("MetricNames", () => {
  it("names seven different metrics of the library", () => {
    const names = Object.entries(ZitadelAttributes)
      .filter(([key]) => key.startsWith("metric"))
      .map(([, value]) => value);
    expect(names).toHaveLength(7);
    expect(new Set(names).size).toBe(names.length);
    for (const name of names) {
      expect(name).toMatch(/^zitadel\.auth\./);
    }
  });
});
