import type { Folder } from "@/lib/folder";

import { AbstractCLIScaffolder } from "./cli";
import { frameworkCli } from "./framework-clis";
import type { NodeEngines } from "./node-engines";
import { removeInstall } from "./remove-install";

/**
 * The `create-qwik` release that scaffolds a Qwik 2 app (`@qwik.dev/core` +
 * `@qwik.dev/router` on Vite 8). `create-qwik@latest` still scaffolds Qwik 1
 * (`@builder.io/qwik-city`), whose `vite <8` peer conflicts with the Qwik 2
 * `@zitadel/sdk-qwik` widgets the pages render, and the moving `rc` dist-tag
 * would follow a future major's release candidate. The generated app declares
 * `^` ranges, so it still picks up Qwik 2 patch releases.
 */
const CREATE_QWIK = frameworkCli("create-qwik");

/**
 * Scaffolds a new Qwik Router app with `create-qwik` (the `empty` starter), then
 * removes the starter `src/routes/index.tsx` so the patcher can write the
 * managed landing page without colliding with boilerplate. `vite.config.ts` is
 * left in place — the Qwik Router integration wires auth through the
 * `src/routes/plugin@zitadel.ts` `onRequest` plugin (a plain route file the
 * patcher writes), so no config edit is needed.
 */
export class QwikRouterScaffolder extends AbstractCLIScaffolder {
  readonly displayName = "Qwik Router";
  readonly supportedFrameworks: ReadonlyArray<string> = ["qwik-router"];

  readonly nodeEngines: NodeEngines = {
    label: "create-qwik",
    spec: CREATE_QWIK,
    fallback: "^18.17.0 || ^20.3.0 || >=21.0.0",
    enforcement: "warn",
  };
  override readonly pinnedPackages: ReadonlyArray<string> = [CREATE_QWIK];

  protected async create(folder: Folder, _framework: string): Promise<void> {
    this.runCommand(
      "npx",
      ["-y", CREATE_QWIK, "empty", ".", "--installDeps=false"],
      folder.rootDir,
    );
    await folder.remove("src/routes/index.tsx", { force: true });
    // Setup must install the workspace packages from the detected registry with
    // npm (no lockfile). `--installDeps=false` already skips create-qwik's own
    // install; removing any install it leaves keeps that true if a future
    // release flips the default.
    await removeInstall(folder);
  }
}
