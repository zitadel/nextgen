import type { Folder } from "@/lib/folder";
import { hasDependency, readPackageJson } from "./package-json";
import { detectDevPort, issuerFromPort } from "./port";
import type { Detector, FrameworkFacts } from "./types";
import { enforceVersionFloor } from "./version-floor";

/**
 * Detects a SolidStart project by its `solid-js` AND `@solidjs/start`
 * dependencies. Like Next.js and Nuxt, SolidStart proxies the auth backend and
 * verifies the session through server middleware (`@zitadel/sdk-solid-start`),
 * not a Vite dev-server proxy — so the patcher wires `src/middleware.ts` and
 * file-based routes.
 *
 * Runs before the Solid detector (which excludes `@solidjs/start`) since
 * SolidStart ships Solid — so a SolidStart project is never mistaken for a bare
 * Solid SPA. Routes/managed files live under `src` (`src/routes`,
 * `src/middleware.ts`).
 */
export class SolidStartDetector implements Detector {
  readonly framework = "solid-start";
  readonly displayName = "SolidStart";
  readonly versionPackage = "@solidjs/start";
  readonly versionFloor = "2";

  async detect(folder: Folder): Promise<FrameworkFacts | null> {
    const pkg = await readPackageJson(folder).catch(() => {
      return undefined;
    });
    if (!pkg || !hasDependency(pkg, "solid-js") || !hasDependency(pkg, "@solidjs/start")) {
      return null;
    }

    // SolidStart 1 registers middleware in app.config.ts and has no
    // vite.config, which the patch edits; refuse up front with a clear reason
    // instead of failing later on a missing config file.
    await enforceVersionFloor(this, pkg, folder.rootDir);

    const devPort = await detectDevPort(folder, pkg);
    return { id: "solid-start", appDir: "src", devPort, url: issuerFromPort(devPort) };
  }
}
