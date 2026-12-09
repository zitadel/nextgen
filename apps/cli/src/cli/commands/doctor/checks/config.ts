import { AbstractSanityCheck, type CheckContext } from "./types";
import { Project } from "@/lib/project";
import { Folder } from "@/lib/folder";

/** Verifies `zitadel.json` exists and parses. */
export class ConfigCheck extends AbstractSanityCheck {
  readonly name = "config";
  readonly path = "zitadel.json";
  protected readonly summary = "zitadel.json parses";

  protected async verify(ctx: CheckContext): Promise<void> {
    await Project.at(Folder.of(ctx.cwd)).config();
  }
}
