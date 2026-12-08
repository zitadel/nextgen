import { join } from "node:path";

import { Folder } from "@/lib/folder";
import { SecretFile } from "@/lib/project/secret-file";

import { AbstractSanityCheck, type CheckContext } from "./types";

/** Verifies `.zitadel/secret` is as private as its filesystem allows, and secures it on fix. */
export class SecretPermissionsCheck extends AbstractSanityCheck {
  readonly name = "secret-permissions";
  readonly path = ".zitadel/secret";
  protected readonly summary = ".zitadel/secret is as private as its filesystem allows";

  /**
   * Checks that `.zitadel/secret` is readable by its owner alone.
   *
   * @param ctx - The project to inspect.
   * @returns Once the file is as private as the filesystem allows.
   * @throws When the file's permissions are wider, naming them.
   */
  protected async verify(ctx: CheckContext): Promise<void> {
    const file = join(ctx.cwd, this.path);
    if (!(await SecretFile.isSecure(file))) {
      const entry = await new Folder(ctx.cwd).stat(this.path);
      throw new Error(`expected 0600, got ${(entry?.mode ?? 0).toString(8)}`);
    }
  }

  /**
   * Narrows the secret's permissions to its owner, unless this is a dry run.
   *
   * @param ctx - The project to repair.
   * @returns Once the permissions are narrowed, or at once on a dry run.
   */
  override async fix(ctx: CheckContext): Promise<void> {
    if (!ctx.dryRun) {
      await SecretFile.secure(join(ctx.cwd, this.path));
    }
  }
}
