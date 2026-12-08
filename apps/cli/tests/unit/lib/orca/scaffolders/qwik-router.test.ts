import { execaSync } from "execa";

import { describe, expect, vi, beforeEach } from "vitest";

import { it } from "@tests/fixtures";

import { frameworkCli } from "@/lib/orca/scaffolders/framework-clis";
import { QwikRouterScaffolder } from "@/lib/orca/scaffolders/qwik-router";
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

describe("QwikRouterScaffolder", () => {
  it("runs `create-qwik` then removes the starter index.tsx", async ({ dir }) => {
    const cwd = await projectIn(dir);
    const starters = ["src/routes/index.tsx"];
    await seedFiles(cwd, starters);
    mockSpawn.mockReturnValue(spawnOk());

    await new QwikRouterScaffolder(SUPPORTED_NODE).scaffold(cwd, "qwik-router");

    const [command, args, opts] = scaffoldingCalls()[0] ?? [];
    expect(command).toBe("npx");
    expect(args).toEqual(["-y", frameworkCli("create-qwik"), "empty", ".", "--installDeps=false"]);
    expect(opts).toMatchObject({ cwd: cwd });
    expect(await survivors(cwd, starters)).toEqual([]);
  });

  describeNodeEngines({
    make: (node, platform) => new QwikRouterScaffolder(node, platform),
    framework: "qwik-router",
    label: "create-qwik",
    spec: frameworkCli("create-qwik"),
    fallback: "^18.17.0 || ^20.3.0 || >=21.0.0",
    enforcement: "warn",
    supported: ["24.15.0", "18.17.0", "20.3.0", "21.0.0"],
    warned: ["19.0.0", "20.2.0"],
    refused: [],
  });

  it("only supports qwik-router", () => {
    const scaffolder = new QwikRouterScaffolder();
    expect(scaffolder.canScaffold("qwik-router")).toBe(true);
    expect(scaffolder.canScaffold("qwik")).toBe(false);
  });
});
