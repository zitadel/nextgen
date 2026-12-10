import { execaSync } from "execa";

import { describe, expect, vi, beforeEach } from "vitest";

import { it } from "@tests/fixtures";

import { Folder } from "@/lib/folder";
import { frameworkCli } from "@/lib/orca/scaffolders/framework-clis";
import { NuxtScaffolder } from "@/lib/orca/scaffolders/nuxt";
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

describe("NuxtScaffolder", () => {
  it("runs nuxi init on a starter commit without an install, then removes the starter app.vue", async ({
    dir,
  }) => {
    const cwd = await projectIn(dir, { "app/app.vue": "starter", "app.vue": "starter" });
    mockSpawn.mockReturnValue(spawnOk());

    await new NuxtScaffolder(SUPPORTED_NODE).scaffold(Folder.of(cwd), "nuxt");

    const [command, args, opts] = scaffoldingCalls()[0] ?? [];
    expect(command).toBe("npx");
    expect(args).toEqual([
      "-y",
      frameworkCli("nuxi"),
      "init",
      ".",
      "--template",
      expect.stringMatching(
        /^https:\/\/codeload\.github\.com\/nuxt\/starter\/tar\.gz\/[0-9a-f]{40}$/,
      ),
      "--packageManager",
      "npm",
      "--no-gitInit",
      "--force",
      "--no-install",
    ]);
    expect(opts).toMatchObject({ cwd });
    // Nuxt 4 puts app.vue under app/; older Nuxt at the root — both removed.
    expect(await Folder.of(cwd).stat("app/app.vue")).toBeUndefined();
    expect(await Folder.of(cwd).stat("app.vue")).toBeUndefined();
  });

  describeNodeEngines({
    make: (node, platform) => new NuxtScaffolder(node, platform),
    framework: "nuxt",
    label: "nuxi",
    spec: frameworkCli("nuxi"),
    fallback: "^22.21.0 || ^24.11.0 || >=26.0.0",
    enforcement: "warn",
    supported: ["24.15.0", "22.21.0", "26.0.0"],
    warned: ["24.5.0", "25.2.0"],
    refused: [],
  });

  it("only supports nuxt", () => {
    const scaffolder = new NuxtScaffolder();
    expect(scaffolder.canScaffold("nuxt")).toBe(true);
    expect(scaffolder.canScaffold("next")).toBe(false);
  });
});
