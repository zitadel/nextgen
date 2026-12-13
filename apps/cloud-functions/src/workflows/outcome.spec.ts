import { afterEach, describe, expect, it, vi } from "vitest";

import { outcomeLine, withOutcome } from "./outcome";

afterEach(() => vi.restoreAllMocks());

describe("a workflow run's outcome line", () => {
  it("names the workflow, the outcome and the run", () => {
    expect(outcomeLine("report-usage", "wrun_1")).toEqual({
      event: "workflow.outcome",
      workflow: "report-usage",
      outcome: "succeeded",
      run_id: "wrun_1",
    });
  });

  it("names a failure's error, never its message, which can carry an email", () => {
    const line = outcomeLine("provision-crm", "wrun_2", new TypeError("ada@example.com exists"));
    expect(line).toMatchObject({ outcome: "failed", error: "TypeError" });
    expect(JSON.stringify(line)).not.toContain("ada@example.com");
  });

  it("is written once when the run succeeds, at info level", async () => {
    const info = vi.spyOn(console, "info").mockImplementation(() => {});
    await expect(withOutcome("sync-entitlements", async () => 7)).resolves.toBe(7);
    expect(info).toHaveBeenCalledOnce();
    expect(JSON.parse(String(info.mock.calls.at(0)?.at(0)))).toMatchObject({
      workflow: "sync-entitlements",
      outcome: "succeeded",
      run_id: null,
    });
  });

  it("is written at error level when the run fails, and the failure still fails the run", async () => {
    const error = vi.spyOn(console, "error").mockImplementation(() => {});
    const failed = withOutcome("provision-billing", async () => {
      throw new Error("Stripe refused");
    });
    await expect(failed).rejects.toThrow("Stripe refused");
    expect(JSON.parse(String(error.mock.calls.at(0)?.at(0)))).toMatchObject({
      workflow: "provision-billing",
      outcome: "failed",
      error: "Error",
    });
  });
});
