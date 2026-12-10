import type { Folder } from "@/lib/folder";
/**
 * The framework-specific facts a {@link Detector} extracts from a project.
 * Everything downstream (the patcher, the issuer, where managed files land)
 * reads these instead of re-deriving framework knowledge, so adding a framework
 * never touches the orchestrator or the commands. Readonly and freshly built.
 *
 * - `id` — the framework id (e.g. `next`), matching the scaffolder/patcher ids.
 * - `appDir` — where routes/managed files live (`app` | `src/app` for Next).
 * - `devPort` — the dev-server port parsed from the project, else the framework
 *   default.
 * - `url` — the local OIDC issuer derived from `devPort`.
 * - `versionMajor` — optional major version of the detected framework package.
 */
export type FrameworkFacts = Readonly<{
  id: string;
  appDir: string;
  devPort: number;
  url: string;
  versionMajor?: number;
}>;

/**
 * Recognises a single framework in an existing project and extracts its
 * {@link FrameworkFacts}. The third per-framework strategy alongside
 * `Scaffolder` (create a project) and `Patcher` (integrate Zitadel), so all
 * framework-specific detection lives in one place.
 */
export interface Detector {
  /** The framework id this detector recognises (used to honour `--framework`). */
  readonly framework: string;
  /** How the setup summary names the framework ("Next.js"). */
  readonly displayName: string;
  /**
   * The npm package whose declared range is the framework's version
   * ("@angular/core" for Angular). The detector looks for this package, and the
   * setup summary reads the version from it.
   */
  readonly versionPackage: string;
  /**
   * The oldest version of {@link versionPackage} the CLI integrates, as a plain
   * semver string (`"15.2.3"`, `"18"`, `"1.6"`). It is a floor only, never a
   * ceiling, and `enforceVersionFloor` is the single place it is enforced. It
   * must track the matching SDK package's peer range (ADR 043).
   */
  readonly versionFloor: string;
  /** Optional reason appended to the upgrade hint when the floor is refused. */
  readonly versionFloorNote?: string;
  /**
   * Probe a folder. Returns {@link FrameworkFacts} when it is a project of this
   * framework, or `null` when it is not (so the orchestrator tries the next
   * detector). MAY throw a `ZitadelError` when the framework is recognised but
   * unsupported (e.g. Next.js Pages Router) — a hard error, distinct from "not
   * this framework", so an unsupported project is never mistaken for an empty
   * directory to scaffold.
   */
  detect(folder: Folder): Promise<FrameworkFacts | null>;
}
