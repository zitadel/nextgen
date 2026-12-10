import { execaSync } from "execa";

import { describe, expect, vi, beforeEach } from "vitest";

import { it } from "@tests/fixtures";

import { Folder } from "@/lib/folder";
import { frameworkCli } from "@/lib/orca/scaffolders/framework-clis";
import { TanStackStartScaffolder } from "@/lib/orca/scaffolders/tanstack-start";
import {
  SUPPORTED_NODE,
  describeNodeEngines,
  projectIn,
  scaffoldingCalls,
} from "@tests/helpers/node-engines";

vi.mock("execa", () => ({ execaSync: vi.fn() }));
const mockSpawn = vi.mocked(execaSync);

function spawnOk(): ReturnType<typeof execaSync> {
  return { exitCode: 0, failed: false, stderr: "", stdout: "" } as ReturnType<typeof execaSync>;
}

beforeEach(() => {
  mockSpawn.mockReset();
});

describe("TanStackStartScaffolder", () => {
  it("runs @tanstack/cli create (full Start mode) without an install, then removes the starter routes/index.tsx", async ({
    dir,
  }) => {
    const cwd = await projectIn(dir, { "src/routes/index.tsx": "starter" });
    mockSpawn.mockReturnValue(spawnOk());

    await new TanStackStartScaffolder(SUPPORTED_NODE).scaffold(Folder.of(cwd), "tanstack-start");

    const [command, args, opts] = scaffoldingCalls()[0] ?? [];
    expect(command).toBe("npx");
    expect(args).toEqual([
      "-y",
      frameworkCli("@tanstack/cli"),
      "create",
      ".",
      "--framework",
      "react",
      "--deployment",
      "nitro",
      "--no-examples",
      "--no-toolchain",
      "--no-intent",
      "--no-git",
      "-y",
      "--no-install",
    ]);
    expect(opts).toMatchObject({ cwd });
    expect(await Folder.of(cwd).stat("src/routes/index.tsx")).toBeUndefined();
  });

  describeNodeEngines({
    make: (node, platform) => new TanStackStartScaffolder(node, platform),
    framework: "tanstack-start",
    label: "@tanstack/cli",
    spec: frameworkCli("@tanstack/cli"),
    fallback: "^20.19.0 || >=22.12.0",
    enforcement: "warn",
    supported: ["24.15.0", "20.19.0", "22.12.0"],
    warned: ["21.0.0", "20.18.0"],
    refused: [],
  });

  it("names the template's generate-routes script as its after-install script", () => {
    expect(new TanStackStartScaffolder().afterInstallScript).toBe("generate-routes");
  });

  it("only supports tanstack-start", () => {
    const scaffolder = new TanStackStartScaffolder();
    expect(scaffolder.canScaffold("tanstack-start")).toBe(true);
    expect(scaffolder.canScaffold("react")).toBe(false);
  });
});
