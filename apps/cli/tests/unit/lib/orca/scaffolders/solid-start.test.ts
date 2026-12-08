import { execaSync } from "execa";

import { describe, expect, vi, beforeEach } from "vitest";

import { it } from "@tests/fixtures";

import { frameworkCli } from "@/lib/orca/scaffolders/framework-clis";
import { SolidStartScaffolder } from "@/lib/orca/scaffolders/solid-start";
import {
  SUPPORTED_NODE,
  describeNodeEngines,
  projectIn,
  scaffoldingCalls,
  seedFiles,
  survivors,
} from "@tests/helpers/node-engines";

vi.mock("execa", () => ({ execaSync: vi.fn() }));
const mockSpawn = vi.mocked(execaSync);

function spawnOk(): ReturnType<typeof execaSync> {
  return { exitCode: 0, failed: false, stderr: "", stdout: "" } as ReturnType<typeof execaSync>;
}

beforeEach(() => {
  mockSpawn.mockReset();
});

describe("SolidStartScaffolder", () => {
  it("runs `create-solid` then removes the starter src/routes/index.tsx", async ({ dir }) => {
    const cwd = await projectIn(dir);
    const starters = ["src/routes/index.tsx"];
    await seedFiles(cwd, starters);
    mockSpawn.mockReturnValue(spawnOk());

    await new SolidStartScaffolder(SUPPORTED_NODE).scaffold(cwd, "solid-start");

    const [command, args, opts] = scaffoldingCalls()[0] ?? [];
    expect(command).toBe("npx");
    expect(args).toEqual([
      "-y",
      frameworkCli("create-solid"),
      ".",
      "basic",
      "--solidstart",
      "--ts",
      "--v2",
    ]);
    expect(opts).toMatchObject({ cwd: cwd });
    expect(await survivors(cwd, starters)).toEqual([]);
  });

  describeNodeEngines({
    make: (node, platform) => new SolidStartScaffolder(node, platform),
    framework: "solid-start",
    label: "create-solid",
    spec: frameworkCli("create-solid"),
    fallback: "^20.19.0 || >=22.12.0",
    enforcement: "warn",
    supported: ["24.15.0", "20.19.0", "22.12.0"],
    warned: ["21.0.0", "20.18.0"],
    refused: [],
  });

  it("only supports solid-start", () => {
    const scaffolder = new SolidStartScaffolder();
    expect(scaffolder.canScaffold("solid-start")).toBe(true);
    expect(scaffolder.canScaffold("solid")).toBe(false);
  });
});
