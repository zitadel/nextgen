import { CliError } from "./errors.ts";
import {
  type Document,
  isKind,
  type Kind,
  type Resource,
  SINGLE_HANDLE,
  SINGLE_KINDS,
} from "./resources.ts";

/** The part of the Zitadel API the CLI calls, so a test can stand in for it. */
export type LoginConfigApi = {
  /** `getLoginConfig`: the live version and each resource's live revision. */
  getLoginConfig(): Promise<{
    version: string;
    resources: readonly { kind: string; handle: string; revision_id: string }[];
  }>;
  /**
   * The answer of the operation that reads one live revision of `kind`, as
   * the server sent it. `undefined` when the API has no such read.
   */
  readRevision(kind: Kind, revisionId: string): Promise<unknown>;
  /** `applyLoginConfig`. Answers the version now live. */
  applyLoginConfig(body: ApplyBody): Promise<{ version: string }>;
  /**
   * `listVariables`: the project's variables by name. One with a value on
   * primary origins has `primary`; a secret's value is never returned.
   */
  listVariables(): Promise<Readonly<Record<string, { primary?: unknown } | undefined>>>;
  /** `getReady`: resolves when the server is up and ready. Needs no credential. */
  ready(): Promise<void>;
  /** `getProject`: the project's name, the origins it serves and its claim. */
  getProject(): Promise<ProjectInfo>;
};

/** What `getProject` says that `doctor` reads. */
export type ProjectInfo = Readonly<{
  name: string;
  origins: readonly { pattern: string }[];
  claim: {
    status: "unclaimed" | "claimed" | "stopped";
    /** When an unclaimed project stops. */
    window_ends_at?: string;
    /** When a project nobody claimed is deleted. */
    deletes_at?: string;
  };
}>;

export type ApplyBody = {
  expected_version: string;
  message: string;
  set?: Record<string, unknown>;
  remove?: { kind: Kind; handle: string }[];
};

/** A project's live login config, each resource in the shape `set` takes. */
export type Live = Readonly<{
  version: string;
  resources: readonly Resource[];
  /** Kinds the project holds that the API cannot hand back. */
  unreadable: readonly Kind[];
}>;

function asObject(value: unknown): Document | undefined {
  return typeof value === "object" && value !== null && !Array.isArray(value)
    ? (value as Document)
    : undefined;
}

/**
 * Cuts a read's answer down to the document `applyLoginConfig` takes for that
 * kind. Each read wraps the document in the revision's own fields (its id,
 * when it was made), which are not part of what a file holds.
 */
export function toDocument(kind: Kind, answer: unknown): Document | undefined {
  const body = asObject(answer);
  if (!body) return undefined;
  switch (kind) {
    case "schema": {
      const schema = asObject(body.schema);
      if (!schema) return undefined;
      // An apply refuses an inline schema that declares `$id`: it is the
      // revision's identity, so the same `$id` could never be a new revision.
      const { $id: _id, ...document } = schema;
      return document;
    }
    case "flow_definition":
      return asObject(body.flow_definition);
    case "branding":
      return asObject(body.branding);
    case "oauth":
      return asObject(body.oauth);
    case "authorization":
      // The model is OpenFGA's DSL, a string; an apply takes it as `model`.
      return typeof body.model === "string" ? { model: body.model } : undefined;
    case "idp":
    case "application":
      return asObject(body.definition);
    case "policy": {
      const config = asObject(body.config);
      return typeof body.policy === "string" && config
        ? { policy: body.policy, config }
        : undefined;
    }
    case "email":
      return undefined;
  }
}

/** Reads a project's whole live login config, one read per resource. */
export async function readLive(api: LoginConfigApi): Promise<Live> {
  const config = await api.getLoginConfig();
  const unreadable = new Set<Kind>();
  const resources: Resource[] = [];

  for (const pointer of config.resources) {
    if (!isKind(pointer.kind)) {
      throw new CliError(
        "unknown_kind",
        `The project's login config holds a "${pointer.kind}", which this version of the CLI does not know.`,
        { hint: "Update the CLI." },
      );
    }
    const kind = pointer.kind;
    const answer = await api.readRevision(kind, pointer.revision_id);
    if (answer === undefined) {
      unreadable.add(kind);
      continue;
    }
    const document = toDocument(kind, answer);
    if (!document) {
      throw new CliError(
        "unreadable_revision",
        `The server's answer for the ${kind} "${pointer.handle}" holds no document.`,
      );
    }
    const handle = (SINGLE_KINDS as readonly Kind[]).includes(kind)
      ? SINGLE_HANDLE
      : pointer.handle;
    resources.push({ kind, handle, document });
  }

  return { version: config.version, resources, unreadable: [...unreadable] };
}
