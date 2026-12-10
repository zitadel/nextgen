import type { Folder } from "@/lib/folder";

import { ZitadelError } from "@/lib/errors";

import { dependencyVersionMajor, hasDependency, readPackageJson } from "./package-json";
import { detectDevPort, issuerFromPort } from "./port";
import type { Detector, FrameworkFacts } from "./types";
import { enforceVersionFloor } from "./version-floor";

/**
 * Detects a Next.js App Router project and extracts its facts: the App Router
 * directory (`app` vs `src/app`), the dev-server port (parsed from the `dev`
 * script / env file, else 3000), and the derived local issuer URL. Owns every
 * Next-specific assumption so the orchestrator and commands stay generic.
 */
export class NextDetector implements Detector {
  readonly framework = "next";
  readonly displayName = "Next.js";
  readonly versionPackage = "next";
  readonly versionFloor = "15.2.3";
  readonly versionFloorNote = "Earlier releases let a request skip middleware (CVE-2025-29927).";

  /**
   * Returns `null` when the folder is not a Next.js project (no `next` dependency),
   * so the orchestrator can try other detectors. Throws
   * `E_UNSUPPORTED_PROJECT_SHAPE` when it is Next.js but lacks an App Router
   * directory (e.g. a Pages Router project), which is a hard error rather than
   * an empty directory to scaffold.
   */
  async detect(folder: Folder): Promise<FrameworkFacts | null> {
    const pkg = await readPackageJson(folder).catch(() => {
      return undefined;
    });
    if (!pkg || !hasDependency(pkg, "next")) {
      return null;
    }

    await enforceVersionFloor(this, pkg, folder.rootDir);

    const appDir = (await dirExists(folder, "app"))
      ? "app"
      : (await dirExists(folder, "src/app"))
        ? "src/app"
        : undefined;
    if (!appDir) {
      throw new ZitadelError(
        "E_UNSUPPORTED_PROJECT_SHAPE",
        "Next.js Pages Router projects are not supported in v1",
        { hint: "Create an App Router project with an app/ or src/app/ directory." },
      );
    }

    const devPort = await detectDevPort(folder, pkg);
    const versionMajor = dependencyVersionMajor(pkg, "next");
    return {
      id: "next",
      appDir,
      devPort,
      url: issuerFromPort(devPort),
      ...(versionMajor === undefined ? {} : { versionMajor }),
    };
  }
}

/**
 * Whether a folder is at `path`. A link to a folder counts as one, and so does a link that
 * leaves the project: the layout is the user's own, and the link is only looked at, never read
 * through. A link to a file inside the project does not count.
 *
 * @param folder - The folder the path is in.
 * @param path - The path to look at, relative to the folder.
 * @returns Whether a folder, or a link that is not to a file, is there.
 */
async function dirExists(folder: Folder, path: string): Promise<boolean> {
  // shortcut: links that leave the project are not supported beyond a plain linked folder. A
  // broken one, or one to a file, counts as a folder, and a linked parent such as `src` throws
  // ELINK. Setup then fails. This is accepted as too rare to handle.
  const entry = await folder.stat(path);
  return entry?.isDirectory === true || (entry?.isLink === true && !entry.isFile);
}
