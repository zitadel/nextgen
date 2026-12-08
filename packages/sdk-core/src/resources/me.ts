import { operations } from "@zitadel/api/generated/operations";

import { getApi, getZitadelConfig, ZITADEL_CONFIGURED_EVENT, type ZitadelApi } from "../config.js";
import { defineResource, type ZitadelResourceFactory } from "./define.js";

/**
 * The operation names of the API that the caller's own session may read, with a store for each.
 * Every name here is a `GET` operation that `GET /users/me` or `GET /sessions/me` scope to the caller.
 */
export const selfReadOperations = [
  "getMyUser",
  "getMyUserSchema",
  "getMySession",
  "listMySessions",
  "listMyPasskeys",
  "listMyIdentityLinks",
  "listMyConsents",
  "getMyPasswordState",
  "listMyPersonalAccessTokens",
  "listMyTeams",
  "listMyProjects",
] as const;

/**
 * The self-scoped operations that change data. They need a write helper before they can be exposed,
 * so the test lists them here until then.
 */
export const pendingWriteOperations = [
  "updateMyUser",
  "revokeMySession",
  "revokeMyConsents",
  "revokeMyConsent",
  "createMyPersonalAccessToken",
  "revokeMyPersonalAccessToken",
] as const;

/**
 * The self-scoped reads that are not exposed as a store, each with the reason.
 */
export const excludedOperations: Readonly<Record<string, string>> = {
  getMySessionCsrfToken: "Returns a request token, not data to render.",
};

type SelfRead = (typeof selfReadOperations)[number] & keyof ZitadelApi;
type Operation<K extends SelfRead> = Extract<ZitadelApi[K], (...args: never[]) => unknown>;
type Params<K extends SelfRead> = NonNullable<Parameters<Operation<K>>[0]>;
type Data<K extends SelfRead> = Awaited<ReturnType<Operation<K>>>;

/**
 * Calls one operation of the configured project's API, filling `project_id` when the operation takes it.
 *
 * A `project_id` the caller passes is sent as given and is not replaced. The server rejects a project
 * that is not the signed-in session's, so a caller cannot read another project through these stores.
 *
 * @param op - The operation name.
 * @param params - The parameters the caller passed.
 * @returns The operation's answer. It rejects when `configureZitadel()` has not run on this page, so a store reports that as an error.
 */
async function callOperation(op: SelfRead, params: unknown): Promise<unknown> {
  const project = getZitadelConfig();
  if (!project) {
    throw new Error("configureZitadel() has not run on this page.");
  }
  const takesProject = operations
    .find((entry) => entry.id === op)
    ?.parameters.some((parameter) => parameter.name === "project_id");
  const withProject = takesProject
    ? { project_id: project.projectId, ...(params as object) }
    : params;
  const api = getApi(project) as unknown as Record<
    string,
    ((p: unknown) => Promise<unknown>) | undefined
  >;
  const call = api[op];
  if (!call) {
    throw new Error(`Unknown operation: ${op}`);
  }
  return call(withProject);
}

/**
 * Builds the store factory for one self-scoped read.
 *
 * @param op - The operation name.
 */
function selfResource<K extends SelfRead>(op: K): ZitadelResourceFactory<Params<K>, Data<K>> {
  return defineResource<Params<K>, Data<K>>(
    (params) => callOperation(op, params) as Promise<Data<K>>,
  );
}

/**
 * The store factory of each self-scoped read, keyed by operation name.
 */
export const selfStores = {
  /**
   * The signed-in user's own profile. Returns the shared store for the given parameters.
   */
  getMyUser: selfResource("getMyUser"),
  /**
   * The user schema that applies to the signed-in user. Returns the shared store for the given parameters.
   */
  getMyUserSchema: selfResource("getMyUserSchema"),
  /**
   * The details of the signed-in user's current session. Returns the shared store for the given parameters.
   */
  getMySession: selfResource("getMySession"),
  /**
   * The signed-in user's sessions. Returns the shared store for the given parameters.
   */
  listMySessions: selfResource("listMySessions"),
  /**
   * The signed-in user's passkeys. Returns the shared store for the given parameters.
   */
  listMyPasskeys: selfResource("listMyPasskeys"),
  /**
   * The identity provider accounts linked to the signed-in user. Returns the shared store for the given parameters.
   */
  listMyIdentityLinks: selfResource("listMyIdentityLinks"),
  /**
   * The consents the signed-in user has granted. Returns the shared store for the given parameters.
   */
  listMyConsents: selfResource("listMyConsents"),
  /**
   * Whether the signed-in user has a password, and its state. Returns the shared store for the given parameters.
   */
  getMyPasswordState: selfResource("getMyPasswordState"),
  /**
   * The signed-in user's personal access tokens. Returns the shared store for the given parameters.
   */
  listMyPersonalAccessTokens: selfResource("listMyPersonalAccessTokens"),
  /**
   * The teams the signed-in user belongs to. Returns the shared store for the given parameters.
   */
  listMyTeams: selfResource("listMyTeams"),
  /**
   * The projects the signed-in user can reach. Returns the shared store for the given parameters.
   */
  listMyProjects: selfResource("listMyProjects"),
} satisfies Record<SelfRead, unknown>;

/**
 * The events that make every self-scoped answer stale: a sign-out, and the project configuration
 * arriving on the page.
 */
const STALE_EVENTS = ["zitadel-signout", ZITADEL_CONFIGURED_EVENT] as const;

/**
 * Reads every self-scoped store built so far again, when the session changes. The session store
 * listens for the same events on `document`, so both stores agree.
 */
function refreshSelfStores(): void {
  for (const factory of Object.values(selfStores)) {
    void factory.refreshCached();
  }
}

if (typeof document !== "undefined") {
  for (const event of STALE_EVENTS) {
    document.addEventListener(event, refreshSelfStores);
  }
}
