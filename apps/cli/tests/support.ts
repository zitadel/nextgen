import { mkdtemp, mkdir, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import path from "node:path";

import { ApiError } from "@zitadel/api/runtime/fetch";

import type { ApplyBody, LoginConfigApi, ProjectInfo } from "../src/lib/live.ts";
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

/**
 * A document as the server keeps it: a policy is its name and config and
 * nothing else, and an application's clients get the defaults spelled out.
 */
function asTheServerKeeps(kind: Kind, document: Document): Document {
  if (kind === "policy") return { policy: document.policy, config: document.config };
  if (kind === "application" && Array.isArray(document.clients)) {
    return {
      ...document,
      clients: (document.clients as Document[]).map((client) => ({ first_party: true, ...client })),
    };
  }
  return document;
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
  /** The names of the variables that have a value on the project. */
  readonly variables = new Set<string>();
  /** Every apply that reached the project, in order. */
  readonly applied: ApplyBody[] = [];
  /** What `getProject` answers. */
  name = "Shop";
  origins: { pattern: string }[] = [{ pattern: "https://shop.example.com" }];
  claim: ProjectInfo["claim"] = { status: "claimed" };
  /** Whether the server answers at all. */
  up = true;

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
    const held = asTheServerKeeps(kind, document);
    const key = keyOf({ kind, handle });
    // The same content keeps its revision.
    if (JSON.stringify(this.#resources.get(key)?.document) === JSON.stringify(held)) return;
    this.#resources.set(key, {
      kind,
      handle,
      revision: `${kind}_${++this.#revision}`,
      document: held,
    });
  }

  #snapshot(): string {
    return JSON.stringify(
      [...this.#resources.entries()].map(([key, { document }]) => [key, document]).sort(),
    );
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

  async ready(): Promise<void> {
    if (!this.up) throw new Error("fetch failed");
  }

  async getProject(): Promise<ProjectInfo> {
    return { name: this.name, origins: this.origins, claim: this.claim };
  }

  async listVariables() {
    return Object.fromEntries(
      [...this.variables].map((name) => [name, { primary: { secret: true } }]),
    );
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
        return { id: revisionId, model: document.model, login_config_version: this.version };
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
    const before = this.#snapshot();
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
    // The server makes no new version of a change that changes nothing.
    if (this.#snapshot() !== before) this.#version++;
    return { version: this.version };
  }
}

export const schema = (objectType: string, properties: Document = { email: { type: "string" } }) =>
  ({ kind: "user-schema", objectType, type: "object", properties }) satisfies Document;

export const policy = (name: string, config: Document) =>
  ({ policy: name, config }) satisfies Document;
