import { mkdir, readdir, readFile, rm, writeFile } from "node:fs/promises";
import path from "node:path";

import { canonical } from "./compare.ts";
import {
  type Document,
  directoryOf,
  fileOf,
  handleKeyOf,
  handleOf,
  isFileSafe,
  type Kind,
  LISTED_KINDS,
  pathOf,
  type Resource,
  SINGLE_HANDLE,
  SINGLE_KINDS,
} from "./resources.ts";

/** Something wrong with a file, found without asking a server. */
export type FileProblem = Readonly<{
  /** Path relative to the config directory, with forward slashes. */
  file: string;
  message: string;
}>;

export type ReadResult = Readonly<{
  resources: readonly Resource[];
  problems: readonly FileProblem[];
}>;

/** The object a file holds, what is wrong with it, or `undefined` when it is not there. */
async function readJson(file: string): Promise<Document | string | undefined> {
  let text: string;
  try {
    text = await readFile(file, "utf8");
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === "ENOENT") return undefined;
    return `cannot be read: ${(error as Error).message}`;
  }
  try {
    const value: unknown = JSON.parse(text);
    if (typeof value !== "object" || value === null || Array.isArray(value)) {
      return "must hold a JSON object";
    }
    return value as Document;
  } catch (error) {
    return `is not valid JSON: ${(error as Error).message}`;
  }
}

async function jsonFilesIn(directory: string): Promise<string[]> {
  try {
    // Every name that ends in `.json` in any case, a link included: a file
    // that is left out here would read as a resource to remove.
    const entries = await readdir(directory, { withFileTypes: true });
    return entries
      .filter((entry) => !entry.isDirectory() && /\.json$/i.test(entry.name))
      .map((entry) => entry.name)
      .sort();
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === "ENOENT") return [];
    throw error;
  }
}

/**
 * Reads the login config files under `configDir`. A file that cannot be used
 * is a problem, never an exception, so every problem is reported at once.
 */
export async function readFiles(configDir: string): Promise<ReadResult> {
  const resources: Resource[] = [];
  const problems: FileProblem[] = [];

  for (const kind of LISTED_KINDS) {
    const directory = directoryOf(kind);
    for (const name of await jsonFilesIn(path.join(configDir, directory))) {
      const file = `${directory}/${name}`;
      if (!name.endsWith(".json")) {
        problems.push({ file, message: "must end in `.json`, in lower case" });
        continue;
      }
      const stem = name.slice(0, -".json".length);
      const document = await readJson(path.join(configDir, directory, name));
      if (document === undefined) continue;
      if (typeof document === "string") {
        problems.push({ file, message: document });
        continue;
      }
      const handle = handleOf(kind, document);
      if (handle === undefined) {
        problems.push({ file, message: `has no \`${handleKeyOf(kind)}\`, which names it` });
        continue;
      }
      if (handle !== stem) {
        problems.push({
          file,
          message: `is named ${stem}.json but its \`${handleKeyOf(kind)}\` is "${handle}"; name the file ${handle}.json`,
        });
        continue;
      }
      resources.push({ kind, handle, document });
    }
  }

  for (const kind of SINGLE_KINDS) {
    const file = fileOf(kind);
    const document = await readJson(path.join(configDir, file));
    // A single file is optional: one that is not there is no problem.
    if (document === undefined) continue;
    if (typeof document === "string") {
      problems.push({ file, message: document });
      continue;
    }
    resources.push({ kind, handle: SINGLE_HANDLE, document });
  }

  return { resources, problems };
}

function serialize(document: unknown): string {
  return `${JSON.stringify(document, null, 2)}\n`;
}

/** Keys a reader looks for first, in this order, wherever an object has them. */
const LEADING_KEYS = ["$schema", "kind", "name", "slug", "policy", "objectType", "title", "type"];

/**
 * A document with its keys in an order that does not change from one write
 * to the next. The server answers an object's keys in no fixed order, so
 * writing its answer as it came would rewrite a file on every pull.
 *
 * The order follows `like`, the document the file held, so an author's order
 * survives a rewrite. A key `like` does not have goes after those it has:
 * the leading keys first, then by name.
 */
function ordered(value: unknown, like: unknown): unknown {
  if (Array.isArray(value)) {
    const previous = Array.isArray(like) ? like : [];
    return value.map((item, index) => ordered(item, previous[index]));
  }
  if (typeof value !== "object" || value === null) return value;
  const source = value as Record<string, unknown>;
  const previous =
    typeof like === "object" && like !== null && !Array.isArray(like)
      ? (like as Record<string, unknown>)
      : {};
  const known = Object.keys(previous).filter((key) => key in source);
  const added = Object.keys(source)
    .filter((key) => !(key in previous))
    .sort((a, b) => {
      const [left, right] = [LEADING_KEYS.indexOf(a), LEADING_KEYS.indexOf(b)];
      if (left !== -1 || right !== -1) {
        return (
          (left === -1 ? LEADING_KEYS.length : left) - (right === -1 ? LEADING_KEYS.length : right)
        );
      }
      return a.localeCompare(b);
    });
  const result: Record<string, unknown> = {};
  for (const key of [...known, ...added]) result[key] = ordered(source[key], previous[key]);
  return result;
}

export type WriteResult = Readonly<{
  written: readonly string[];
  unchanged: readonly string[];
  deleted: readonly string[];
}>;

/**
 * Makes the files under `configDir` equal to `resources`: writes each, and
 * deletes the file of a resource that is no longer among them. `keep` names
 * kinds whose files are left alone, for a kind the server cannot read back.
 */
export async function writeFiles(
  configDir: string,
  resources: readonly Resource[],
  keep: readonly Kind[] = [],
): Promise<WriteResult> {
  const written: string[] = [];
  const unchanged: string[] = [];
  const deleted: string[] = [];
  const wanted = new Set<string>();

  for (const resource of resources) {
    if (!isFileSafe(resource.handle)) {
      throw new Error(
        `the ${resource.kind} "${resource.handle}" has a handle that cannot be a file name`,
      );
    }
    const file = pathOf(resource.kind, resource.handle);
    wanted.add(file);
    const target = path.join(configDir, file);
    const held = await readJson(target);
    const current = typeof held === "object" ? held : undefined;
    // A file that says the same is left as its author wrote it: the same
    // content in another key order, or with a default spelled out, is no
    // reason to touch it.
    if (
      current &&
      JSON.stringify(canonical(resource.kind, current)) ===
        JSON.stringify(canonical(resource.kind, resource.document))
    ) {
      unchanged.push(file);
      continue;
    }
    await mkdir(path.dirname(target), { recursive: true });
    await writeFile(target, serialize(ordered(resource.document, current)));
    written.push(file);
  }

  const existing: string[] = [];
  for (const kind of LISTED_KINDS) {
    if (keep.includes(kind)) continue;
    const directory = directoryOf(kind);
    for (const name of await jsonFilesIn(path.join(configDir, directory))) {
      existing.push(`${directory}/${name}`);
    }
  }
  for (const kind of SINGLE_KINDS) {
    if (keep.includes(kind)) continue;
    existing.push(fileOf(kind));
  }
  // On a file system that ignores case, `Login.json` is the file `login.json`
  // was just written to.
  const written_ = new Set([...wanted].map((file) => file.toLowerCase()));
  for (const file of existing) {
    if (written_.has(file.toLowerCase())) continue;
    const target = path.join(configDir, file);
    const there = await readFile(target).then(
      () => true,
      () => false,
    );
    if (!there) continue;
    await rm(target);
    deleted.push(file);
  }

  return { written: written.sort(), unchanged: unchanged.sort(), deleted: deleted.sort() };
}
