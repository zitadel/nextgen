import { execaSync } from "execa";

import { describe, expect, vi, beforeEach } from "vitest";

import { it } from "@tests/fixtures";

import { Folder } from "@/lib/folder";
import { frameworkCli, frameworkCliVersion } from "@/lib/orca/scaffolders/framework-clis";
import { SvelteScaffolder } from "@/lib/orca/scaffolders/svelte";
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

describe("SvelteScaffolder", () => {
  it("runs create-vite then removes the starter App.svelte/lib/Counter.svelte", async ({ dir }) => {
    const cwd = await projectIn(dir, {
      "src/App.svelte": "starter",
      "src/lib/Counter.svelte": "starter",
    });
    mockSpawn.mockReturnValue(spawnOk());

    await new SvelteScaffolder(SUPPORTED_NODE).scaffold(Folder.of(cwd), "svelte");

    const [command, args, opts] = scaffoldingCalls()[0] ?? [];
    expect(command).toBe("npm");
    expect(args).toEqual([
      "create",
      `vite@${frameworkCliVersion("create-vite")}`,
      ".",
      "--",
      "--template",
      "svelte-ts",
    ]);
    expect(opts).toMatchObject({ cwd });
    expect(await Folder.of(cwd).stat("src/App.svelte")).toBeUndefined();
    expect(await Folder.of(cwd).stat("src/lib/Counter.svelte")).toBeUndefined();
  });

  describeNodeEngines({
    make: (node, platform) => new SvelteScaffolder(node, platform),
    framework: "svelte",
    label: "create-vite",
    spec: frameworkCli("create-vite"),
    fallback: "^20.19.0 || >=22.12.0",
    enforcement: "warn",
    supported: ["24.15.0", "20.19.0", "22.12.0"],
    warned: ["21.0.0", "20.18.0"],
    refused: [],
  });

  it("only supports svelte", () => {
    const scaffolder = new SvelteScaffolder();
    expect(scaffolder.canScaffold("svelte")).toBe(true);
    expect(scaffolder.canScaffold("react")).toBe(false);
  });
});
