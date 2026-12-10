import { execaSync } from "execa";

import { describe, expect, vi, beforeEach } from "vitest";

import { it } from "@tests/fixtures";

import { Folder } from "@/lib/folder";
import { frameworkCli } from "@/lib/orca/scaffolders/framework-clis";
import { AngularScaffolder } from "@/lib/orca/scaffolders/angular";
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
  mockSpawn.mockReturnValue(spawnOk());
});

describe("AngularScaffolder", () => {
  it("runs ng new without an install, then removes the starter app.ts/app.html", async ({
    dir,
  }) => {
    const cwd = await projectIn(dir, {
      "src/app/app.ts": "starter",
      "src/app/app.html": "starter",
      "src/app/app.css": "starter",
    });

    await new AngularScaffolder(SUPPORTED_NODE).scaffold(Folder.of(cwd), "angular");

    const [command, args, opts] = scaffoldingCalls()[0] ?? [];
    expect(command).toBe("npx");
    // ng new rejects "." as a project name, so a slug from the dir is passed
    // with --directory . to populate the current directory.
    expect(args).toEqual([
      "-y",
      frameworkCli("@angular/cli"),
      "new",
      "proj",
      "--directory",
      ".",
      "--defaults",
      "--style=css",
      "--ssr=false",
      "--skip-git",
      "--skip-install",
    ]);
    expect(opts).toMatchObject({ cwd });
    expect(await Folder.of(cwd).stat("src/app/app.ts")).toBeUndefined();
    expect(await Folder.of(cwd).stat("src/app/app.html")).toBeUndefined();
    expect(await Folder.of(cwd).stat("src/app/app.css")).toBeUndefined();
  });

  describeNodeEngines({
    make: (node, platform) => new AngularScaffolder(node, platform),
    framework: "angular",
    label: "The Angular CLI",
    spec: frameworkCli("@angular/cli"),
    fallback: "^22.22.3 || ^24.15.0 || >=26.0.0",
    enforcement: "refuse",
    supported: ["24.15.0", "22.22.3", "26.0.0"],
    warned: ["23.11.0", "25.2.0"],
    refused: ["24.12.0", "22.21.0", "27.0.0", "21.7.0"],
  });

  it("only supports angular", () => {
    const scaffolder = new AngularScaffolder();
    expect(scaffolder.canScaffold("angular")).toBe(true);
    expect(scaffolder.canScaffold("react")).toBe(false);
  });
});
