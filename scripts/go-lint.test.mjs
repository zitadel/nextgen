import { afterEach, expect, test, vi } from "vitest";

import { run } from "./dev-process.mjs";
import { main, passFlags } from "./go-lint.mjs";

vi.mock("./dev-process.mjs", async (importOriginal) => ({
  ...(await importOriginal()),
  run: vi.fn(async () => undefined),
}));

afterEach(() => {
  vi.clearAllMocks();
  vi.unstubAllEnvs();
});

test("an analyzer pass joins its tags to a -tags in the caller's GOFLAGS", () => {
  expect(passFlags("-tags=foo", ["noconsole"])).toBe("-tags=foo,noconsole");
});

test("an analyzer pass keeps the caller's other GOFLAGS", () => {
  expect(passFlags("-mod=mod -tags=foo", ["noconsole"])).toBe("-mod=mod -tags=foo,noconsole");
});

test("an analyzer pass without tags sets none", () => {
  expect(passFlags(undefined, ["", ""])).toBe("");
});

// The task graph lets a task that names noconsole run beside the console's
// build (task-graph.test.mjs), which holds only while every pass compiles
// without the console.
test("every analyzer pass carries the tags the script is given", async () => {
  vi.stubEnv("GOFLAGS", "");

  await main("noconsole");

  const passes = vi
    .mocked(run)
    .mock.calls.filter(([command]) => command === "go")
    .map(([, , options]) => options.env.GOFLAGS);
  expect(passes).toEqual([
    "-tags=noconsole",
    "-tags=noconsole,postgres_integration",
    "-tags=noconsole,spanner_integration",
    "-tags=noconsole,sqlite_integration",
  ]);
});
