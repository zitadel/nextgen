import { join } from "node:path";

import { File, Folder } from "@/lib/folder";
import { AbstractSanityCheck, type CheckContext } from "./types";

/** The keys `.env.example` must document for a Zitadel-managed project. */
const REQUIRED_KEYS = ["ZITADEL_PROJECT_ID", "ZITADEL_ENVIRONMENT", "ZITADEL_ISSUER"];

/** Verifies `.env.example` documents the required Zitadel keys; appends any missing. */
export class EnvExampleCheck extends AbstractSanityCheck {
  readonly name = "env-example";
  readonly path = ".env.example";
  protected readonly summary = ".env.example references required keys";

  /**
   * Checks that `.env.example` names every key a managed project needs.
   *
   * @param ctx - The project to inspect.
   * @returns Once every key is found.
   * @throws When `.env.example` is missing, or a key is not in it.
   */
  protected async verify(ctx: CheckContext): Promise<void> {
    const contents = await File.of(join(ctx.cwd, ".env.example")).readIfExists();
    if (contents === undefined) {
      throw Object.assign(new Error(`${this.path} is missing`), { code: "ENOENT" });
    }
    for (const key of REQUIRED_KEYS) {
      if (!contents.includes(`${key}=`)) {
        throw new Error(`missing ${key}`);
      }
    }
  }

  /**
   * Adds the missing keys to `.env.example`, creating it when it is absent.
   *
   * @param ctx - The project to repair.
   * @returns Once the keys are added, or at once when none is missing.
   * @throws When `.env.example` is a link out of the project, or a folder where a file belongs.
   */
  override async fix(ctx: CheckContext): Promise<void> {
    const path = join(ctx.cwd, ".env.example");
    const existing = (await File.of(path).readIfExists()) ?? "";
    const missing = REQUIRED_KEYS.filter((key) => {
      return !existing.includes(`${key}=`);
    });
    if (missing.length === 0 || ctx.dryRun) {
      return;
    }
    const prefix = existing.length > 0 && !existing.endsWith("\n") ? "\n" : "";
    await Folder.of(ctx.cwd).writeText(
      this.path,
      `${existing}${prefix}${missing
        .map((key) => {
          return `${key}=`;
        })
        .join("\n")}\n`,
    );
  }
}
