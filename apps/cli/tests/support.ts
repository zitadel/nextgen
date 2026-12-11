import { mkdtemp, mkdir, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import path from "node:path";

import { ApiError } from "@zitadel/api/runtime/fetch";

import type { ApplyBody, LoginConfigApi } from "../src/lib/live.ts";
import {
  type Document,
  handleOf,
  isListedKind,
  type Kind,
  keyOf,
  LISTED_KINDS,
  SINGLE_HANDLE,
  SINGLE_KINDS,
  setKeyOf,
} from "../src/lib/resources.ts";

/** A temporary directory, removed when the test ends. */
export async function temporaryDirectory(): Promise<string> {
  const directory = await mkdtemp(path.join(tmpdir(), "zitadel-cli-"));
  onTestFinished(() => rm(directory, { recursive: true, force: true }));
  return directory;
}

export async function writeJson(directory: string, file: string, value: unknown): Promise<void> {
  const target = path.join(directory, file);
  await mkdir(path.dirname(target), { recursive: true });
  await writeFile(target, `${JSON.stringify(value, null, 2)}\n`);
}

export async function readJson(directory: string, file: string): Promise<Document> {
  return JSON.parse(await readFile(path.join(directory, file), "utf8")) as Document;
}

type Stored = { kind: Kind; handle: string; revision: string; document: Document };

/**
 * A project's login config in memory, answering as the server does: a read
 * wraps the document in the revision's own fields, an apply is a patch that
 * is refused when another change went live in between, and email settings
 * cannot be read back.
 */
export class FakeProject implements LoginConfigApi {
  #version = 1;
  #revision = 0;
  readonly #resources = new Map<string, Stored>();
  /** Every apply that reached the project, in order. */
  readonly applied: ApplyBody[] = [];

  constructor(initial: readonly { kind: Kind; document: Document }[] = []) {
    for (const { kind, document } of initial) this.#store(kind, document);
  }

  get version(): string {
    return `rel_${this.#version}`;
  }

  /** The live document of one resource, as the project holds it. */
  documentOf(kind: Kind, handle: string = SINGLE_HANDLE): Document | undefined {
    return this.#resources.get(keyOf({ kind, handle }))?.document;
  }

  /** A change made on the project directly, behind the files' back. */
  changeDirectly(kind: Kind, document: Document): void {
    this.#store(kind, document);
    this.#version++;
  }

  #store(kind: Kind, document: Document): void {
    const handle = isListedKind(kind) ? handleOf(kind, document) : SINGLE_HANDLE;
    if (handle === undefined) throw new Error(`a ${kind} without a handle`);
    this.#resources.set(keyOf({ kind, handle }), {
      kind,
      handle,
      revision: `${kind}_${++this.#revision}`,
      document,
    });
  }

  async getLoginConfig(): ReturnType<LoginConfigApi["getLoginConfig"]> {
    return {
      version: this.version,
      resources: [...this.#resources.values()].map(({ kind, handle, revision }) => ({
        kind,
        handle,
        revision_id: revision,
      })),
    };
  }

  async readRevision(kind: Kind, revisionId: string): Promise<unknown> {
    if (kind === "email") return undefined;
    const stored = [...this.#resources.values()].find(
      (resource) => resource.kind === kind && resource.revision === revisionId,
    );
    if (!stored) throw new Error(`no ${kind} revision ${revisionId}`);
    const { document } = stored;
    switch (kind) {
      case "schema":
        return { id: revisionId, schema: { $id: revisionId, ...document } };
      case "flow_definition":
        return { id: revisionId, project_id: "proj_1", flow_definition: document };
      case "branding":
        return { id: revisionId, branding: document };
      case "oauth":
        return { id: revisionId, oauth: document };
      case "authorization":
        return { id: revisionId, model: document };
      case "policy":
        return { id: "pol_1", revision_id: revisionId, project_id: "proj_1", ...document };
      default:
        return {
          id: `${kind}_1`,
          revision_id: revisionId,
          slug: stored.handle,
          definition: document,
        };
    }
  }

  async applyLoginConfig(body: ApplyBody) {
    if (body.expected_version !== this.version) {
      throw new ApiError(
        409,
        "http://zitadel.test/api/v1/login_config",
        { code: "rel.login_config_conflict", message: "the login config changed" },
        "PUT /login_config returned 409",
      );
    }
    this.applied.push(body);
    for (const kind of LISTED_KINDS) {
      for (const document of (body.set?.[setKeyOf(kind)] as Document[] | undefined) ?? []) {
        this.#store(kind, document);
      }
    }
    for (const kind of SINGLE_KINDS) {
      const document = body.set?.[setKeyOf(kind)] as Document | undefined;
      if (document) this.#store(kind, document);
    }
    for (const pointer of body.remove ?? []) this.#resources.delete(keyOf(pointer));
    this.#version++;
    return { version: this.version };
  }
}

export const schema = (objectType: string, properties: Document = { email: { type: "string" } }) =>
  ({ kind: "user-schema", objectType, type: "object", properties }) satisfies Document;

export const policy = (name: string, config: Document) =>
  ({ policy: name, config }) satisfies Document;
