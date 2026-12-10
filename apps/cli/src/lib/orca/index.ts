import { basename, dirname, relative, resolve } from "node:path";

import { ZitadelError } from "@/lib/errors";
import { File, Folder } from "@/lib/folder";

import { detectors } from "./detectors";
import { detectDevPort } from "./detectors/port";
import type { Detector, FrameworkFacts } from "./detectors/types";
import { ManagedFile } from "./managed-file";
import { patchers } from "./patchers";
import type { Patcher } from "./patchers/types";
import { ScaffoldManifestFile } from "./scaffold-manifest";
import type { ScaffoldManifest } from "@/lib/sync/types";
import { scaffolders } from "./scaffolders";
import { ScaffoldWorkspace } from "./scaffold-workspace";
import type { Scaffolder } from "./scaffolders/types";

export { issuerFromPort } from "./detectors/port";
export type { Detector, FrameworkFacts } from "./detectors/types";

/** One framework the CLI can scaffold from scratch, surfaced to the picker. */
export type FrameworkChoice = Readonly<{ id: string; displayName: string }>;

export type ScaffoldTarget = Readonly<{
  scaffoldable: boolean;
  reason?: string;
  entries: ReadonlyArray<string>;
}>;

/**
 * A new app {@link Orca.scaffoldUndoably} created. Call `keep` or `undo`, once:
 * until then, what the scaffold replaced waits beside the directory.
 */
export type UndoableScaffold = Readonly<{
  facts: FrameworkFacts;
  /** Keeps the new app, and lets go of what it replaced. */
  keep(): Promise<void>;
  /**
   * Removes the new app and what was written into the directory since, and
   * puts back what the directory held: an entry it did not hold goes, and so
   * does one added inside a directory it held; an entry the scaffold replaced
   * comes back. An edit to a file it already held stays.
   */
  undo(): Promise<void>;
}>;

/** A new app {@link Orca.scaffold} can create, as far as it is known before it exists. */
export type PlannedApp = Readonly<{
  framework: string;
  /**
   * The dev port to offer for the app. It has no `dev` script yet to read one
   * from, so this is the port a `.env` file in the directory declares, which
   * the scaffold keeps, else the default.
   */
  devPort: number;
}>;

/**
 * Orchestrates the three per-framework strategies — detectors (recognise an
 * existing project and extract its facts), scaffolders (create a project), and
 * patchers (integrate Zitadel) — over their respective registries. It resolves
 * the right strategy for a framework and drives the detect/scaffold lifecycle;
 * how a patcher applies its work (file operations vs an LLM agent) stays
 * internal to that patcher. Registries are injected so tests can supply fakes.
 */
export class Orca {
  /**
   * Whether a file's text says the CLI generated it and still owns it, which is what `doctor` and
   * `eject` ask before they touch a file.
   *
   * @param contents - The file's text.
   * @returns `true` when the text carries the managed-file marker.
   */
  static isManaged(contents: string): boolean {
    return new ManagedFile(contents).isManaged();
  }

  /**
   * The content hash of one scaffolded file, as the scaffold manifest records
   * it: of the raw text, answering "are these still the bytes setup wrote?".
   *
   * @param contents - The file's text.
   * @returns The hash.
   */
  static scaffoldHash(contents: string): string {
    return ScaffoldManifestFile.hash(contents);
  }

  /**
   * Reads the scaffold manifest from `.zitadel/state.json`.
   *
   * @param folder - The project's folder.
   * @returns The manifest, or `undefined` when it is missing or malformed,
   *   which sends the doctor's managed-files check into its template-derived
   *   fallback.
   */
  static readManifest(folder: Folder): Promise<ScaffoldManifest | undefined> {
    return new ScaffoldManifestFile(folder).read();
  }

  /**
   * Records which managed app files `setup` wrote, with each one's hash and
   * ownership class, in `.zitadel/state.json`.
   *
   * @param options - What setup wrote, and where.
   */
  static writeManifest(
    options: { folder: Folder } & Parameters<ScaffoldManifestFile["write"]>[0],
  ): Promise<void> {
    return new ScaffoldManifestFile(options.folder).write(options);
  }

  private readonly detectors: ReadonlyArray<Detector>;
  private readonly scaffolders: ReadonlyArray<Scaffolder>;
  private readonly patchers: ReadonlyArray<Patcher>;
  private readonly localDirectory: string;

  /**
   * @param detectors - The strategies that recognise an existing project.
   * @param scaffolders - The strategies that create a project.
   * @param patchers - The strategies that integrate Zitadel.
   * @param localDirectory - The folder, relative to a project, where a started
   *   local server keeps its state (`.zitadel/runtime`). A scaffold treats it as
   *   not being in the way.
   */
  constructor(
    detectors: ReadonlyArray<Detector>,
    scaffolders: ReadonlyArray<Scaffolder>,
    patchers: ReadonlyArray<Patcher>,
    localDirectory: string,
  ) {
    this.detectors = detectors;
    this.scaffolders = scaffolders;
    this.patchers = patchers;
    this.localDirectory = localDirectory;
  }

  /**
   * Detects the framework in a folder and extracts its {@link FrameworkFacts},
   * honouring an explicit `requested` framework. Throws
   * `E_FRAMEWORK_NOT_DETECTED` when nothing matches, and `E_CONFLICT` when
   * the folder holds an app of a framework other than `requested`; a detector's
   * `E_UNSUPPORTED_PROJECT_SHAPE` (recognised but unsupported) propagates.
   */
  async detect(folder: Folder, requested?: string): Promise<FrameworkFacts> {
    const candidates = requested
      ? this.detectors.filter((detector) => {
          return detector.framework === requested;
        })
      : this.detectors;
    if (requested && candidates.length === 0) {
      throw new ZitadelError("E_FRAMEWORK_NOT_DETECTED", `Unsupported framework "${requested}"`, {
        hint: `Supported frameworks: ${this.frameworkIds().join(", ")}.`,
      });
    }
    for (const detector of candidates) {
      const facts = await detector.detect(folder);
      if (facts) {
        return facts;
      }
    }
    if (requested) {
      // An app the requested framework's detector does not recognise is still
      // an app. Reported as not detected, it would read as a directory to
      // scaffold into, where `--force` creates a new app over this one.
      for (const detector of this.detectors) {
        if (detector.framework === requested) {
          continue;
        }
        const facts = await detector.detect(folder);
        if (facts) {
          throw this.frameworkMismatch(requested, facts.id);
        }
      }
    }
    throw new ZitadelError(
      "E_FRAMEWORK_NOT_DETECTED",
      "Could not detect a supported app framework",
      {
        hint: "Run setup from your app project directory, pass --cwd <path-to-app>, or run setup from an empty directory to scaffold a new app.",
      },
    );
  }

  /**
   * Non-throwing detection: returns `undefined` instead of raising for a
   * project that is absent, unrecognised, or recognised-but-unsupported, so
   * callers (e.g. `eject`) can probe and degrade gracefully.
   */
  async tryDetect(folder: Folder): Promise<FrameworkFacts | undefined> {
    try {
      return await this.detect(folder);
    } catch (error) {
      if (
        error instanceof ZitadelError &&
        (error.code === "E_FRAMEWORK_NOT_DETECTED" || error.code === "E_UNSUPPORTED_PROJECT_SHAPE")
      ) {
        return undefined;
      }
      throw error;
    }
  }

  /**
   * What stands in the way of scaffolding into a folder.
   *
   * @param folder - The folder to scaffold into.
   * @returns Whether it can be scaffolded, and what it holds.
   */
  inspectScaffoldTarget(folder: Folder): Promise<ScaffoldTarget> {
    return inspectScaffoldTarget(folder, this.localDirectory);
  }

  /** Whether the folder is safe for an in-place framework scaffold. */
  async isFreshScaffoldTarget(folder: Folder): Promise<boolean> {
    return (await this.inspectScaffoldTarget(folder)).scaffoldable;
  }

  /**
   * Describes the new `framework` app {@link scaffold} would create in a folder,
   * without touching the directory, so a caller can ask its questions first and
   * create the app only once it has every answer. Refuses up front what would
   * stop the app later: a framework no scaffolder can create or no patcher can
   * integrate.
   */
  async planScaffold(folder: Folder, framework: string): Promise<PlannedApp> {
    this.scaffolderFor(framework);
    this.patcherFor(framework);
    return { framework, devPort: await detectDevPort(folder, {}) };
  }

  /**
   * Creates a new `framework` project in a folder, then re-detects it to return
   * the resulting {@link FrameworkFacts}. Throws `E_CONFLICT` when the directory
   * already contains a project ("already scaffolded") and `E_VALIDATION` when no
   * scaffolder supports the framework.
   */
  async scaffold(folder: Folder, framework: string, force = false): Promise<FrameworkFacts> {
    const scaffold = await this.scaffoldUndoably(folder, framework, force);
    await scaffold.keep();
    return scaffold.facts;
  }

  /**
   * {@link scaffold}, undoable until the caller keeps the new app: for a caller
   * with more to do before the app is worth keeping, which puts the directory
   * back as it was when that fails. A scaffold that fails itself is undone
   * before this throws.
   */
  async scaffoldUndoably(
    folder: Folder,
    framework: string,
    force = false,
  ): Promise<UndoableScaffold> {
    const target = await this.inspectScaffoldTarget(folder);
    if (!target.scaffoldable && !force) {
      throw new ZitadelError("E_CONFLICT", `Cannot scaffold: ${folder.rootDir} is not empty`, {
        hint:
          `${target.reason ? `${target.reason} ` : ""}Pass --force to scaffold into a ` +
          "non-empty directory, or run setup from an existing supported app project.",
        details: { entries: target.entries },
      });
    }
    // A directory that does not exist yet is created only now, so a refusal or
    // a dry run leaves no trace of it, and an undo removes it again with any
    // parent it took to create it.
    const created = await this.topmostMissing(folder.rootDir);
    if (created !== undefined) {
      await Folder.of(dirname(created)).mkdir(relative(dirname(created), folder.rootDir));
    }
    const before = await listEntries(folder);
    const workspace = await ScaffoldWorkspace.open(folder, target.entries);
    const undo = () => {
      return created === undefined
        ? undoScaffold(folder, before, workspace)
        : Folder.of(dirname(created)).remove(basename(created), { recursive: true, force: true });
    };
    // Starting from a resolved promise puts the scaffolder lookup, which throws
    // for an unknown framework, under the same undo as the scaffold itself.
    const facts = await Promise.resolve()
      .then(() => {
        return this.scaffolderFor(framework).scaffold(workspace?.work ?? folder, framework);
      })
      .then(() => {
        return workspace?.moveInto();
      })
      .then(() => {
        return this.detect(folder, framework);
      })
      .catch(async (error: unknown) => {
        await undo();
        throw error;
      });
    return {
      facts,
      undo,
      keep: async () => {
        await workspace?.drop();
      },
    };
  }

  /**
   * The topmost folder on the way to `path` that does not exist yet, which creating
   * `path` makes first.
   *
   * @param path - An absolute path.
   * @returns The topmost missing folder, or `undefined` when `path` exists.
   * @throws `E_CONFLICT` when a link that points nowhere is in the way, since creating `path`
   *   would create the link's target, wherever it points, and any other failure to look. The
   *   path is the user's own, so a link on it that leads somewhere is followed.
   */
  private async topmostMissing(path: string): Promise<string | undefined> {
    const parent = dirname(path);
    if (parent === path || (await File.of(path).stat()) !== undefined) {
      return undefined;
    }
    if ((await Folder.of(parent).list("."))?.includes(basename(path)) === true) {
      throw new ZitadelError(
        "E_CONFLICT",
        `Cannot scaffold: ${path} is a link that points nowhere`,
        {
          hint: "Remove the link, or point it at an existing folder, and run setup again.",
        },
      );
    }
    return (await this.topmostMissing(parent)) ?? path;
  }

  /**
   * Resolves the scaffolder for a framework, throwing `E_VALIDATION` (with the
   * available list) when none matches.
   */
  scaffolderFor(framework: string): Scaffolder {
    const scaffolder = this.scaffolders.find((candidate) => {
      return candidate.canScaffold(framework);
    });
    if (!scaffolder) {
      throw new ZitadelError("E_VALIDATION", `No scaffolder supports "${framework}"`, {
        hint: `Available frameworks: ${this.availableFrameworks()
          .map((f) => {
            return f.id;
          })
          .join(", ")}.`,
      });
    }
    return scaffolder;
  }

  /**
   * Resolves the patcher for a framework, throwing `E_VALIDATION` when none
   * matches (e.g. a framework that can be scaffolded but not yet integrated).
   */
  patcherFor(framework: string): Patcher {
    const patcher = this.patchers.find((candidate) => {
      return candidate.canPatch(framework);
    });
    if (!patcher) {
      throw new ZitadelError("E_VALIDATION", `No patcher supports "${framework}"`, {
        hint: "Zitadel integration currently supports Next.js.",
      });
    }
    return patcher;
  }

  /** The frameworks that can be scaffolded, derived from the scaffolder registry. */
  availableFrameworks(): ReadonlyArray<FrameworkChoice> {
    return this.scaffolders.map((scaffolder) => {
      return {
        id: scaffolder.supportedFrameworks[0] ?? scaffolder.displayName,
        displayName: scaffolder.displayName,
      };
    });
  }

  private frameworkIds(): ReadonlyArray<string> {
    return this.detectors.map((detector) => {
      return detector.framework;
    });
  }

  /** A framework's name as people write it ("Next.js" for `next`), or its id when it has none. */
  displayName(id: string): string {
    return (
      this.availableFrameworks().find((framework) => {
        return framework.id === id;
      })?.displayName ?? id
    );
  }

  /** `cwd` holds a `detected` app, and setup was asked to set up a `requested` one. */
  private frameworkMismatch(requested: string, detected: string): ZitadelError {
    const name = (id: string) => {
      return this.displayName(id);
    };
    return new ZitadelError(
      "E_CONFLICT",
      `Setup detects ${name(detected)} here, not ${name(requested)}`,
      {
        hint:
          `Rerun setup without --framework, or with --framework ${detected}, to set up this ` +
          `app, or point --cwd at the ${name(requested)} app you meant. Setup never scaffolds ` +
          "a new app over one it detects, --force or not.",
        details: { requested, detected },
      },
    );
  }
}

/** {@link Orca} wired with the default detector, scaffolder, and patcher registries. */
export function createOrca(localDirectory: string): Orca {
  return new Orca(detectors, scaffolders, patchers, localDirectory);
}

/**
 * What stands in the way of scaffolding a framework into a folder.
 *
 * @param folder - The folder to scaffold into.
 * @param localDirectory - Where a started local server keeps its state, which
 *   does not count as in the way.
 * @returns Whether the directory can be scaffolded, and what it holds.
 */
export async function inspectScaffoldTarget(
  folder: Folder,
  localDirectory: string,
): Promise<ScaffoldTarget> {
  // A fresh scaffold needs an empty directory. We deliberately keep no allowlist
  // of other tools' "harmless" entries (`.claude`, editor settings, …): that list
  // is a maintenance treadmill, and each tool invents new metadata. Anything
  // present means not-fresh, and `--force` is the single, explicit override.
  //
  // The one exception is what `zitadel start` itself leaves, so that `start`
  // and then `setup` work in a new directory: the local runtime, and the
  // `.gitignore` line that keeps it out of git. `scaffold()` moves both aside
  // while the generator runs and merges the `.gitignore` back.
  // A scaffold target that does not exist yet has no entries: the scaffold
  // creates it, as a framework's own generator creates `my-app`, so a `--cwd`
  // naming the new app's directory works before that directory does.
  const names = [...((await folder.list(".")) ?? [])].sort();
  const others: string[] = [];
  for (const name of names) {
    if (!(await isLocalRuntimeEntry(folder, name, localDirectory))) {
      others.push(name);
    }
  }
  if (others.length === 0) {
    return { scaffoldable: true, entries: names };
  }
  return {
    scaffoldable: false,
    reason: `Directory is not empty (contains ${others.join(", ")}).`,
    entries: names,
  };
}

/**
 * Whether a project directory is a directory, or does not exist yet, which a
 * scaffold creates. One that is a file, or lies under one, is not.
 *
 * @param cwd - The project directory.
 * @returns Whether the directory can be scaffolded into, or created.
 * @throws When a path on the way cannot be looked at.
 */
export async function isDirectoryOrMissing(cwd: string): Promise<boolean> {
  const path = resolve(cwd);
  const parent = dirname(path);
  if (parent === path) {
    return true;
  }
  const entry = await File.of(path).stat();
  return entry === undefined ? isDirectoryOrMissing(parent) : entry.isDirectory;
}

/**
 * Whether `name` in a folder is one of the entries `zitadel start` writes
 * (`ensureLocalState`): a `.zitadel` that holds nothing but the local runtime,
 * or a `.gitignore` that holds nothing but the line ignoring it. Either may be
 * empty once `reset` has removed the runtime.
 *
 * @param folder - The project folder.
 * @param name - An entry in it.
 * @param localDirectory - Where a started local server keeps its state.
 * @returns Whether the entry is only what `start` wrote.
 */
async function isLocalRuntimeEntry(
  folder: Folder,
  name: string,
  localDirectory: string,
): Promise<boolean> {
  try {
    if (name === dirname(localDirectory)) {
      const inside = await folder.list(name);
      return (
        inside?.every((entry) => {
          return entry === basename(localDirectory);
        }) === true
      );
    }
    if (name === ".gitignore") {
      const text = await folder.readIfExists(name);
      return (
        text?.split(/\r?\n/).every((line) => {
          return ["", `${localDirectory}/`].includes(line.trim());
        }) === true
      );
    }
  } catch {
    // Not a directory, or not a readable file: not what `start` wrote.
  }
  return false;
}

/**
 * What a directory holds: each entry, with the entries inside it when it is a
 * directory, so an undo can tell what was added since.
 */
type DirectoryListing = ReadonlyMap<string, ReadonlySet<string> | undefined>;

/**
 * Lists what a directory holds, and what each folder in it holds. A link counts
 * as a file, whatever it points to.
 *
 * @param folder - The project folder.
 * @returns The listing to undo against.
 */
async function listEntries(folder: Folder): Promise<DirectoryListing> {
  const listing = new Map<string, ReadonlySet<string> | undefined>();
  for (const name of (await folder.list(".")) ?? []) {
    const entry = await folder.stat(name);
    listing.set(
      name,
      entry?.isDirectory === true && !entry.isLink ? new Set(await folder.list(name)) : undefined,
    );
  }
  return listing;
}

/**
 * Puts a folder back to `before`: removes what the scaffold and anything after
 * it added, including entries added inside a directory the folder already held,
 * then moves back what is still in the backup, which the scaffold replaced or
 * a failure kept from coming back.
 *
 * @param folder - The project folder.
 * @param before - What the directory held before the scaffold.
 * @param workspace - The workspace the scaffold ran in, when it had one.
 */
async function undoScaffold(
  folder: Folder,
  before: DirectoryListing,
  workspace: ScaffoldWorkspace | undefined,
): Promise<void> {
  const replaced = new Set(await workspace?.replaced());
  for (const entry of (await folder.list(".")) ?? []) {
    const inside = before.get(entry);
    if (!before.has(entry) || replaced.has(entry)) {
      await folder.remove(entry, { recursive: true, force: true });
    } else if (inside !== undefined) {
      for (const child of (await folder.list(entry)) ?? []) {
        if (!inside.has(child)) {
          await folder.remove(`${entry}/${child}`, { recursive: true, force: true });
        }
      }
    }
  }
  await workspace?.restoreInto();
  await workspace?.drop();
}
