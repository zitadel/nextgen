/**
 * The self-scoped reads that take a `project_id`, shared by the browser stores and the server read.
 *
 * The list is written out rather than looked up in the generated operations table, because that
 * table is large and a lookup would pull all of it into every browser bundle that binds a hook. A
 * test checks the list against the table, so it cannot drift from the OpenAPI document.
 *
 * @module
 */

/**
 * The operation names of the self-scoped reads whose request takes a `project_id`. Every read named
 * here gets the configured project when its options leave `project_id` out, `undefined` or `null`.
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
  "listMyProjects",
]);
