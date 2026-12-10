import { execaSync } from "execa";

import { describe, expect, vi, beforeEach } from "vitest";

import { it } from "@tests/fixtures";

import { Folder } from "@/lib/folder";
import { frameworkCli, frameworkCliVersion } from "@/lib/orca/scaffolders/framework-clis";
import { SolidScaffolder } from "@/lib/orca/scaffolders/solid";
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

describe("SolidScaffolder", () => {
  it("runs create-vite then removes the starter App.tsx/App.css", async ({ dir }) => {
    const cwd = await projectIn(dir, { "src/App.tsx": "starter", "src/App.css": "starter" });
    mockSpawn.mockReturnValue(spawnOk());

    await new SolidScaffolder(SUPPORTED_NODE).scaffold(Folder.of(cwd), "solid");

    const [command, args, opts] = scaffoldingCalls()[0] ?? [];
    expect(command).toBe("npm");
    expect(args).toEqual([
      "create",
      `vite@${frameworkCliVersion("create-vite")}`,
      ".",
      "--",
      "--template",
      "solid-ts",
    ]);
    expect(opts).toMatchObject({ cwd });
    expect(await Folder.of(cwd).stat("src/App.tsx")).toBeUndefined();
    expect(await Folder.of(cwd).stat("src/App.css")).toBeUndefined();
  });

  describeNodeEngines({
    make: (node, platform) => new SolidScaffolder(node, platform),
    framework: "solid",
    label: "create-vite",
    spec: frameworkCli("create-vite"),
    fallback: "^20.19.0 || >=22.12.0",
    enforcement: "warn",
    supported: ["24.15.0", "20.19.0", "22.12.0"],
    warned: ["21.0.0", "20.18.0"],
    refused: [],
  });

  it("only supports solid", () => {
    const scaffolder = new SolidScaffolder();
    expect(scaffolder.canScaffold("solid")).toBe(true);
    expect(scaffolder.canScaffold("react")).toBe(false);
  });
});
