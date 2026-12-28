import type { RoleAssignmentExpand } from '../../models/index.js';

/**
 * Options for the getRoleAssignment operation.
 */
export interface GetRoleAssignmentOptions {
  /** Extra principal fields to add onto `user` or `team`. It takes the same values and needs the same `user.read` and `team.read` scopes as `POST /role_assignments/query`. */
  readonly expand?: Set<RoleAssignmentExpand>;
}
