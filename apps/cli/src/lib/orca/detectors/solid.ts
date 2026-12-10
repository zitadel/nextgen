import type { Folder } from "@/lib/folder";
import { hasDependency, readPackageJson } from "./package-json";
import { detectDevPort, issuerFromPort } from "./port";
import type { Detector, FrameworkFacts } from "./types";
import { enforceVersionFloor } from "./version-floor";

/**
 * Detects a Vite + Solid single-page app: depends on `solid-js` and `vite` but
 * NOT `@solidjs/start` (SolidStart is its own meta-framework and ships Solid).
 * The source dir is `src`, the dev port comes from the project, and the issuer
 * is derived from it.
 */
export class SolidDetector implements Detector {
  readonly framework = "solid";
  readonly displayName = "Solid";
  readonly versionPackage = "solid-js";
  readonly versionFloor = "1.6";

  async detect(folder: Folder): Promise<FrameworkFacts | null> {
    const pkg = await readPackageJson(folder).catch(() => {
      return undefined;
    });
    if (
      !pkg ||
      hasDependency(pkg, "@solidjs/start") ||
      !hasDependency(pkg, this.versionPackage) ||
      !hasDependency(pkg, "vite")
    ) {
      return null;
    }

    await enforceVersionFloor(this, pkg, folder.rootDir);

    const devPort = await detectDevPort(folder, pkg);
    return { id: "solid", appDir: "src", devPort, url: issuerFromPort(devPort) };
  }
}
