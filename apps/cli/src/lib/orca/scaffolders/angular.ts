import { basename } from "node:path";

import type { Folder } from "@/lib/folder";
import { AbstractCLIScaffolder } from "./cli";
import { frameworkCli } from "./framework-clis";
import type { NodeEngines } from "./node-engines";

/** The Angular CLI setup runs, for both `ng new` and the engine lookup. */
const ANGULAR_CLI = frameworkCli("@angular/cli");

/**
 * Derives a valid Angular project name from the target directory. `ng new`
 * validates the name against `^[a-zA-Z0-9-~][a-zA-Z0-9-._~]*$` and rejects `.`,
 * so we slugify the directory's basename (lowercase, non-alphanumerics → `-`)
 * and guarantee a leading letter by prefixing `app-` when the slug does not
 * start with one (`app-zitadel` when the basename slugifies to nothing).
 */
function angularProjectName(cwd: string): string {
  const slug = basename(cwd)
    .toLowerCase()
    .replace(/[^a-z0-9-]+/g, "-")
    .replace(/^-+|-+$/g, "");
  return /^[a-z]/.test(slug) ? slug : `app-${slug || "zitadel"}`;
}

/**
 * Scaffolds a new Angular app with the Angular CLI, then removes the starter
 * `app.ts`/`app.html` root component (and its now-unreferenced `app.css`) so the
 * patcher can write the managed ones without colliding with boilerplate. The
 * managed component uses only `templateUrl`, so `app.css` would otherwise be a
 * dangling file eject never cleans up. Unlike `create-vite`/`nuxi`, `ng new`
 * needs a real project name plus `--directory .` to populate the current dir.
 *
 * The Angular CLI refuses Node versions outside its `engines.node` range, so
 * {@link nodeEngines} declares it with `refuse` enforcement and the base
 * class checks the range before `ng new` runs. It installs nothing: setup's
 * own install step does, once, and not under `--skip-install`.
 */
export class AngularScaffolder extends AbstractCLIScaffolder {
  readonly displayName = "Angular";
  readonly supportedFrameworks: ReadonlyArray<string> = ["angular"];
  protected override readonly requiresValidFolderName = false;
  readonly nodeEngines: NodeEngines = {
    label: "The Angular CLI",
    spec: ANGULAR_CLI,
    fallback: "^22.22.3 || ^24.15.0 || >=26.0.0",
    enforcement: "refuse",
  };
  override readonly pinnedPackages: ReadonlyArray<string> = [ANGULAR_CLI];

  protected async create(folder: Folder, _framework: string): Promise<void> {
    this.runCommand(
      "npx",
      [
        "-y",
        ANGULAR_CLI,
        "new",
        angularProjectName(folder.rootDir),
        "--directory",
        ".",
        "--defaults",
        "--style=css",
        "--ssr=false",
        "--skip-git",
        // Setup installs once, after it has added the SDKs, and not at all
        // under --skip-install; an install here would ignore that flag.
        "--skip-install",
      ],
      folder.rootDir,
    );
    await folder.remove("src/app/app.ts", { force: true });
    await folder.remove("src/app/app.html", { force: true });
    await folder.remove("src/app/app.css", { force: true });
  }
}
