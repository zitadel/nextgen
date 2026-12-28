/**
 * Options for the getPlatformUser operation.
 */
export interface GetPlatformUserOptions {
  /** Serves the user only when they hold an active membership in this team, and answers `404` otherwise. Use the `id` that `createTeam` (`POST /teams`) returns or `queryTeams` (`POST /teams/query`) lists.  This is team membership, not lifecycle ownership: it asks which team the user collaborates in, not which team may deprovision them. The owning team is reported separately as `metadata.lifecycle_owner_team_id`, and a user can belong to many teams while owning their own lifecycle.  Only active memberships match. A user who has been invited but has not accepted is not served.  It reads the user's memberships, so it takes the same permission as the `team_id` filter on `POST /users/query`: `team_membership.read` for a project secret, read on the whole project for a console session. Otherwise the answer is `403 user.permission_denied`. */
  readonly teamId?: string;
}
