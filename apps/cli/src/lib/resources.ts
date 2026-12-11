/**
 * The resources a login config holds, as the files and the API name them.
 *
 * A file is the document `applyLoginConfig` takes for that resource under
 * `set`, verbatim: there is no format of the CLI's own (ADR 098 §2).
 */

/** One resource's document, as the API takes it. */
export type Document = Record<string, unknown>;

/** A kind a project holds several of, each named by a handle. */
const LISTED = {
  schema: { directory: "schemas", setKey: "schemas", handleKey: "objectType" },
  flow_definition: { directory: "flows", setKey: "flow_definitions", handleKey: "name" },
  policy: { directory: "policies", setKey: "policies", handleKey: "policy" },
  idp: { directory: "idps", setKey: "idps", handleKey: "slug" },
  application: { directory: "applications", setKey: "applications", handleKey: "slug" },
} as const;

/** A kind a project holds one of. Its handle is always `default`. */
const SINGLE = {
  branding: { file: "branding.json", setKey: "branding" },
  oauth: { file: "oauth.json", setKey: "oauth" },
  email: { file: "email.json", setKey: "email" },
  authorization: { file: "authorization.json", setKey: "authorization" },
} as const;

export type ListedKind = keyof typeof LISTED;
export type SingleKind = keyof typeof SINGLE;
export type Kind = ListedKind | SingleKind;

export const LISTED_KINDS = Object.keys(LISTED) as ListedKind[];
export const SINGLE_KINDS = Object.keys(SINGLE) as SingleKind[];

/** The handle of a kind a project has one of. */
export const SINGLE_HANDLE = "default";

/** One resource of a login config: on disk, or live on a project. */
export type Resource = Readonly<{
  kind: Kind;
  handle: string;
  document: Document;
}>;

export function isKind(value: string): value is Kind {
  return value in LISTED || value in SINGLE;
}

export function isListedKind(kind: Kind): kind is ListedKind {
  return kind in LISTED;
}

export function directoryOf(kind: ListedKind): string {
  return LISTED[kind].directory;
}

export function fileOf(kind: SingleKind): string {
  return SINGLE[kind].file;
}

/** The key of `applyLoginConfig`'s `set` that carries this kind. */
export function setKeyOf(kind: Kind): string {
  return isListedKind(kind) ? LISTED[kind].setKey : SINGLE[kind].setKey;
}

/** The property of a document that is its handle, such as a flow's `name`. */
export function handleKeyOf(kind: ListedKind): string {
  return LISTED[kind].handleKey;
}

/** The handle a document names itself by, or `undefined` when it names none. */
export function handleOf(kind: ListedKind, document: Document): string | undefined {
  const handle = document[LISTED[kind].handleKey];
  return typeof handle === "string" && handle !== "" ? handle : undefined;
}

/**
 * Whether a handle can be a file name. A handle comes from the server on
 * `pull`, so it must never reach outside the config directory.
 */
export function isFileSafe(handle: string): boolean {
  return /^[A-Za-z0-9][A-Za-z0-9._-]*$/.test(handle) && !handle.includes("..");
}

/** Project-relative path of a resource's file, with forward slashes. */
export function pathOf(kind: Kind, handle: string): string {
  return isListedKind(kind) ? `${LISTED[kind].directory}/${handle}.json` : SINGLE[kind].file;
}

/** `kind:handle`, the key two sides of a comparison meet on. */
export function keyOf(resource: Pick<Resource, "kind" | "handle">): string {
  return `${resource.kind}:${resource.handle}`;
}

const VARIABLE = /\$\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\}\}/g;

/** The names of the variables the documents reference as `${{ NAME }}`, sorted. */
export function variablesIn(resources: readonly Resource[]): string[] {
  const names = new Set<string>();
  for (const resource of resources) {
    for (const match of JSON.stringify(resource.document).matchAll(VARIABLE)) {
      if (match[1]) names.add(match[1]);
    }
  }
  return [...names].sort();
}
