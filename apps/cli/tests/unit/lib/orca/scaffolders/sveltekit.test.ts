import { execaSync } from "execa";

import { describe, expect, vi, beforeEach } from "vitest";

import { it } from "@tests/fixtures";

import { Folder } from "@/lib/folder";
import { frameworkCli } from "@/lib/orca/scaffolders/framework-clis";
import { SvelteKitScaffolder } from "@/lib/orca/scaffolders/sveltekit";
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

describe("SvelteKitScaffolder", () => {
  it("runs `sv create` without an install, then removes the starter +page.svelte", async ({
    dir,
  }) => {
    const cwd = await projectIn(dir, {
      "src/routes/+page.svelte": "starter",
      "src/routes/+layout.svelte": "starter",
    });
    mockSpawn.mockReturnValue(spawnOk());

    await new SvelteKitScaffolder(SUPPORTED_NODE).scaffold(Folder.of(cwd), "sveltekit");

    const [command, args, opts] = scaffoldingCalls()[0] ?? [];
    expect(command).toBe("npx");
    expect(args).toEqual([
      "-y",
      frameworkCli("sv"),
      "create",
      ".",
      "--template",
      "minimal",
      "--types",
      "ts",
      "--no-add-ons",
      "--no-install",
    ]);
    expect(opts).toMatchObject({ cwd });
    expect(await Folder.of(cwd).stat("src/routes/+page.svelte")).toBeUndefined();
    expect(await Folder.of(cwd).stat("src/routes/+layout.svelte")).toBeUndefined();
  });

  describeNodeEngines({
    make: (node, platform) => new SvelteKitScaffolder(node, platform),
    framework: "sveltekit",
    label: "sv",
    spec: frameworkCli("sv"),
    fallback: "^20.19.0 || >=22.12.0",
    enforcement: "warn",
    supported: ["24.15.0", "20.19.0", "22.12.0"],
    warned: ["21.0.0", "20.18.0"],
    refused: [],
  });

  it("only supports sveltekit", () => {
    const scaffolder = new SvelteKitScaffolder();
    expect(scaffolder.canScaffold("sveltekit")).toBe(true);
    expect(scaffolder.canScaffold("svelte")).toBe(false);
  });
});
