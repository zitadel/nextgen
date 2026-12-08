/**
 * The self-scoped reads that name a project in their path, shared by the browser stores and the
 * server read, and the options each read takes.
 *
 * The lists are written out rather than looked up in the generated operations table, because that
 * table is large and a lookup would pull all of it into every browser bundle that binds a hook. A
 * test checks the lists against the table, so they cannot drift from the OpenAPI document.
 *
 * @module
 */
import type {
  ListMyConsentsParams,
  ListMyIdentityLinksParams,
  ListMyPasskeysParams,
  ListMyPersonalAccessTokensParams,
  ListMyProjectsParams,
  ListMySessionsParams,
  ListMyTeamsParams,
} from "@zitadel/api/generated/model";

/**
 * The operation names of the self-scoped reads whose path names a project,
 * `/projects/{project_id}/...`. Every read named here goes to the configured project when its
 * options leave `project_id` out, `undefined` or `null`.
 *
 * @internal
 */
export const projectScopedReads: ReadonlySet<string> = new Set([
  "getMyUser",
  "getMyUserSchema",
  "getMySession",
  "listMySessions",
  "listMyPasskeys",
  "listMyIdentityLinks",
  "listMyConsents",
  "getMyPasswordState",
  "listMyTeams",
]);

/**
 * The operation names of the self-scoped reads that take query parameters.
 *
 * @internal
 */
export const queryReads: ReadonlySet<string> = new Set([
  "listMySessions",
  "listMyPasskeys",
  "listMyIdentityLinks",
  "listMyConsents",
  "listMyTeams",
  "listMyPersonalAccessTokens",
  "listMyProjects",
]);

/**
 * The project option of a read whose path names a project. Left out, `undefined` or `null`, the
 * read goes to the configured project, or on the server to the session's project.
 */
export interface ZitadelProjectOption {
  /**
   * The project the read goes to.
   */
  project_id?: string | null;
}

/**
 * The options of each self-scoped read: its query parameters and, for a read whose path names a
 * project, the project.
 */
export interface ZitadelSelfReadOptions {
  getMyUser: ZitadelProjectOption;
  getMyUserSchema: ZitadelProjectOption;
  getMySession: ZitadelProjectOption;
  listMySessions: ListMySessionsParams & ZitadelProjectOption;
  listMyPasskeys: ListMyPasskeysParams & ZitadelProjectOption;
  listMyIdentityLinks: ListMyIdentityLinksParams & ZitadelProjectOption;
  listMyConsents: ListMyConsentsParams & ZitadelProjectOption;
  getMyPasswordState: ZitadelProjectOption;
  listMyPersonalAccessTokens: ListMyPersonalAccessTokensParams;
  listMyTeams: ListMyTeamsParams & ZitadelProjectOption;
  listMyProjects: ListMyProjectsParams;
}

/**
 * Returns the arguments a generated self-scoped read takes before its request options: the project
 * for a read whose path names one, then the query parameters for a read that takes them.
 *
 * @param operation - The operation name.
 * @param options - The read's options, as a hook or the server read takes them.
 * @param projectId - The project a project-scoped read goes to when the options name none.
 * @returns The arguments, in the generated function's order.
 *
 * @internal
 */
export function selfReadArguments(
  operation: string,
  options: Readonly<Record<string, unknown>> | undefined,
  projectId: string,
): unknown[] {
  const args: unknown[] = [];
  let query: Record<string, unknown> = { ...options };
  if (projectScopedReads.has(operation)) {
    const { project_id: named, ...rest } = query;
    args.push(typeof named === "string" && named !== "" ? named : projectId);
    query = rest;
  }
  if (queryReads.has(operation)) {
    args.push(Object.keys(query).length > 0 ? query : undefined);
  }
  return args;
}
