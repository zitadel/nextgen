import {
  normalizeFlowBody,
  normalizeIdpBody,
  normalizeSchemaBody,
} from "@zitadel/config/normalize";

import { type Document, type Kind, keyOf, type Resource } from "./resources.ts";

/**
 * What applying the files would do to one resource of the project.
 *
 * `unknown` is a resource the server cannot read back, so the files cannot be
 * compared with it; applying sets it again, which changes nothing when the
 * content is the same.
 */
type Change = "add" | "change" | "remove" | "same" | "unknown";

export type Difference = Readonly<{
  kind: Kind;
  handle: string;
  change: Change;
  /** For `change`: the JSON paths that differ, the first few. */
  paths?: readonly string[];
}>;

function sortKeys(value: unknown): unknown {
  if (Array.isArray(value)) return value.map(sortKeys);
  if (typeof value !== "object" || value === null) return value;
  const sorted: Record<string, unknown> = {};
  for (const key of Object.keys(value).sort()) {
    sorted[key] = sortKeys((value as Record<string, unknown>)[key]);
  }
  return sorted;
}

/**
 * The form two documents are compared in. A field the server echoes and the
 * author never wrote, or a default one side spells out, is no difference
 * (`@zitadel/config/normalize`). Key order is none either.
 */
export function canonical(kind: Kind, document: Document): unknown {
  // A schema's `$id` is its revision's identity, which the server assigns:
  // the files never carry it, and a live document always does.
  const { $id: _id, ...withoutId } = document;
  switch (kind) {
    case "schema":
      return sortKeys(normalizeSchemaBody(withoutId));
    case "flow_definition":
      return sortKeys(normalizeFlowBody(document));
    case "idp":
      return sortKeys(normalizeIdpBody(document));
    case "policy":
      // The server keeps a policy's name and config and drops what else a
      // file carries, such as `$schema`.
      return sortKeys({ policy: document.policy, config: document.config });
    default:
      return sortKeys(document);
  }
}

const MAX_PATHS = 12;

function differingPaths(left: unknown, right: unknown, at: string, into: string[]): void {
  if (into.length >= MAX_PATHS) return;
  if (JSON.stringify(left) === JSON.stringify(right)) return;
  const bothObjects =
    typeof left === "object" && left !== null && typeof right === "object" && right !== null;
  if (!bothObjects || Array.isArray(left) !== Array.isArray(right)) {
    into.push(at || "(the whole document)");
    return;
  }
  if (Array.isArray(left) && Array.isArray(right)) {
    const length = Math.max(left.length, right.length);
    for (let index = 0; index < length; index++) {
      differingPaths(left[index], right[index], `${at}[${index}]`, into);
    }
    return;
  }
  const a = left as Record<string, unknown>;
  const b = right as Record<string, unknown>;
  for (const key of [...new Set([...Object.keys(a), ...Object.keys(b)])].sort()) {
    differingPaths(a[key], b[key], at ? `${at}.${key}` : key, into);
  }
}

/**
 * What applying `files` would do to a project whose login config is `live`,
 * one entry per resource on either side, sorted by kind and handle.
 * `unreadable` names kinds the server holds but cannot hand back.
 */
export function compare(
  files: readonly Resource[],
  live: readonly Resource[],
  unreadable: readonly Kind[] = [],
): Difference[] {
  const liveByKey = new Map(live.map((resource) => [keyOf(resource), resource]));
  const fileKeys = new Set(files.map(keyOf));
  const differences: Difference[] = [];

  for (const file of files) {
    if (unreadable.includes(file.kind)) {
      differences.push({ kind: file.kind, handle: file.handle, change: "unknown" });
      continue;
    }
    const other = liveByKey.get(keyOf(file));
    if (!other) {
      differences.push({ kind: file.kind, handle: file.handle, change: "add" });
      continue;
    }
    const mine = canonical(file.kind, file.document);
    const theirs = canonical(other.kind, other.document);
    const paths: string[] = [];
    differingPaths(theirs, mine, "", paths);
    differences.push(
      paths.length === 0
        ? { kind: file.kind, handle: file.handle, change: "same" }
        : { kind: file.kind, handle: file.handle, change: "change", paths },
    );
  }
  for (const resource of live) {
    if (fileKeys.has(keyOf(resource)) || unreadable.includes(resource.kind)) continue;
    differences.push({ kind: resource.kind, handle: resource.handle, change: "remove" });
  }

  return differences.sort(
    (a, b) => a.kind.localeCompare(b.kind) || a.handle.localeCompare(b.handle),
  );
}

/**
 * Whether an apply has nothing to send. A resource that cannot be compared is
 * sent every time: the server makes no new version of what it already holds.
 */
export function nothingToSend(differences: readonly Difference[]): boolean {
  return differences.every(({ change }) => change === "same");
}

/** Whether the files and the project agree, as far as they can be compared. */
export function inSync(differences: readonly Difference[]): boolean {
  return differences.every(({ change }) => change === "same" || change === "unknown");
}
