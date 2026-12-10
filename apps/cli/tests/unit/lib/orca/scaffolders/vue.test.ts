import { execaSync } from "execa";

import { describe, expect, vi, beforeEach } from "vitest";

import { it } from "@tests/fixtures";

import { Folder } from "@/lib/folder";
import { frameworkCli, frameworkCliVersion } from "@/lib/orca/scaffolders/framework-clis";
import { VueScaffolder } from "@/lib/orca/scaffolders/vue";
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

describe("VueScaffolder", () => {
  it("runs create-vite then removes the starter App.vue/HelloWorld.vue", async ({ dir }) => {
    const cwd = await projectIn(dir, {
      "src/App.vue": "starter",
      "src/components/HelloWorld.vue": "starter",
    });
    mockSpawn.mockReturnValue(spawnOk());

    await new VueScaffolder(SUPPORTED_NODE).scaffold(Folder.of(cwd), "vue");

    const [command, args, opts] = scaffoldingCalls()[0] ?? [];
    expect(command).toBe("npm");
    expect(args).toEqual([
      "create",
      `vite@${frameworkCliVersion("create-vite")}`,
      ".",
      "--",
      "--template",
      "vue-ts",
    ]);
    expect(opts).toMatchObject({ cwd });
    expect(await Folder.of(cwd).stat("src/App.vue")).toBeUndefined();
    expect(await Folder.of(cwd).stat("src/components/HelloWorld.vue")).toBeUndefined();
  });

  describeNodeEngines({
    make: (node, platform) => new VueScaffolder(node, platform),
    framework: "vue",
    label: "create-vite",
    spec: frameworkCli("create-vite"),
    fallback: "^20.19.0 || >=22.12.0",
    enforcement: "warn",
    supported: ["24.15.0", "20.19.0", "22.12.0"],
    warned: ["21.0.0", "20.18.0"],
    refused: [],
  });

  it("only supports vue", () => {
    const scaffolder = new VueScaffolder();
    expect(scaffolder.canScaffold("vue")).toBe(true);
    expect(scaffolder.canScaffold("react")).toBe(false);
  });
});
