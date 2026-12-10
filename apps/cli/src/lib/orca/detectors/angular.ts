import type { Folder } from "@/lib/folder";
import { hasDependency, readPackageJson } from "./package-json";
import { detectDevPort, issuerFromPort } from "./port";
import type { Detector, FrameworkFacts } from "./types";
import { enforceVersionFloor } from "./version-floor";

/**
 * Detects an Angular project by its `@angular/core` dependency. The app dir is
 * `src/app` (where the patcher writes `app.ts`/`app.html`), the dev port comes
 * from the project (else the default), and the issuer is derived from it.
 * Angular's dev server (`@angular/build:dev-server`)
 * is Vite-based but configured via `angular.json` + a `proxy.conf.cjs`, not a
 * `vite.config.ts` — handled by the Angular patcher.
 *
 * The SDK components use signal inputs and outputs, stable from Angular 19, so a project
 * below the declared floor fails fast with `E_UNSUPPORTED_PROJECT_SHAPE` instead of scaffolding files
 * that won't compile.
 */
export class AngularDetector implements Detector {
  readonly framework = "angular";
  readonly displayName = "Angular";
  readonly versionPackage = "@angular/core";
  readonly versionFloor = "19";

  async detect(folder: Folder): Promise<FrameworkFacts | null> {
    const pkg = await readPackageJson(folder).catch(() => {
      return undefined;
    });
    if (!pkg || !hasDependency(pkg, this.versionPackage)) {
      return null;
    }

    await enforceVersionFloor(this, pkg, folder.rootDir);

    const devPort = await detectDevPort(folder, pkg);
    return { id: "angular", appDir: "src/app", devPort, url: issuerFromPort(devPort) };
  }
}
