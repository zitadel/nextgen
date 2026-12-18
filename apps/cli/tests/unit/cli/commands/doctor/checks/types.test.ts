import { describe, expect, it } from "vitest";

import { AbstractSanityCheck, type CheckContext } from "@/cli/commands/doctor/checks/types";
import { ZitadelError } from "@/lib/errors";
import { FolderError } from "@/lib/folder/errors";
import { JsonShapeError } from "@/lib/json-error";
import { ProjectError } from "@/lib/project/errors";
import { LocalServerError } from "@/lib/server";
import { ConfigError } from "@/lib/zitadel";

class Throwing extends AbstractSanityCheck {
  readonly name = "throwing";
  readonly path = "zitadel.json";
  protected readonly summary = "fine";

  private readonly error: Error;

  constructor(error: Error) {
    super();
    this.error = error;
  }

  protected verify(): Promise<void> {
    return Promise.reject(this.error);
  }
}

const context = { folder: { rootDir: "/app" } } as unknown as CheckContext;

function errno(code: string): Error {
  return Object.assign(new Error(code), { code });
}

describe("AbstractSanityCheck.run", () => {
  it.each<readonly [string, Error]>([
    ["EACCES", errno("EACCES")],
    ["EPERM", errno("EPERM")],
    ["EEXIST", errno("EEXIST")],
    [
      "ConfigError",
      new ConfigError("bad", { reason: "broken-files", details: { code: "EACCES" } }),
    ],
    ["FolderError", new FolderError("folder-not-a-folder", "a", "a is not a folder")],
    ["JsonShapeError", new JsonShapeError("zitadel.json")],
    ["LocalServerError", new LocalServerError("not-running", "E_AUTH", "no", {})],
  ])("gives no code to a check that failed on %s", async (_name, error) => {
    const outcome = await new Throwing(error).run(context);

    expect(outcome.status).toBe("fail");
    expect(outcome.code).toBeUndefined();
  });

  it.each<readonly [string, Error]>([
    ["ZitadelError", new ZitadelError("E_AUTH", "no")],
    ["ProjectError", new ProjectError("no", { code: "E_AUTH", reason: "project-config-missing" })],
  ])("keeps the code of a %s", async (_name, error) => {
    const outcome = await new Throwing(error).run(context);

    expect(outcome.code).toBe("E_AUTH");
  });
});
