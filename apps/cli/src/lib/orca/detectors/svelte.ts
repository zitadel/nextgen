import type { Folder } from "@/lib/folder";
import { hasDependency, readPackageJson } from "./package-json";
import { detectDevPort, issuerFromPort } from "./port";
import type { Detector, FrameworkFacts } from "./types";
import { enforceVersionFloor } from "./version-floor";

/**
 * Detects a Vite + Svelte single-page app: depends on `svelte` and `vite` but
 * NOT `@sveltejs/kit` (SvelteKit is its own meta-framework and ships Svelte).
 * The source dir is `src`, the dev port comes from the project, and the issuer
 * is derived from it.
 */
export class SvelteDetector implements Detector {
  readonly framework = "svelte";
  readonly displayName = "Svelte";
  readonly versionPackage = "svelte";
  readonly versionFloor = "5";

  async detect(folder: Folder): Promise<FrameworkFacts | null> {
    const pkg = await readPackageJson(folder).catch(() => {
      return undefined;
    });
    if (
      !pkg ||
      hasDependency(pkg, "@sveltejs/kit") ||
      !hasDependency(pkg, this.versionPackage) ||
      !hasDependency(pkg, "vite")
    ) {
      return null;
    }

    await enforceVersionFloor(this, pkg, folder.rootDir);

    const devPort = await detectDevPort(folder, pkg);
    return { id: "svelte", appDir: "src", devPort, url: issuerFromPort(devPort) };
  }
}
