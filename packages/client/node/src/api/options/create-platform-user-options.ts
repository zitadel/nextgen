/**
 * Options for the createPlatformUser operation.
 */
export interface CreatePlatformUserOptions {
  /** Adds the new user to this team: creating the user also creates an active membership in it. Omit it to create a user with no memberships. Use the `id` that `createTeam` (`POST /teams`) returns or `queryTeams` (`POST /teams/query`) lists. The team must be active, or the request answers `400`.  This is team membership, not lifecycle ownership. It does not decide who may deprovision the user, and the created user stays self-owned unless `lifecycle_owner_team_id` names a team. The owning team is reported on reads as `metadata.lifecycle_owner_team_id`.  The team also scopes team-unique attributes for this create: an attribute the schema marks unique per team is checked against this team's members. */
  readonly teamId?: string;
  /** Makes this team the owner of the new user's lifecycle, and the user an active member of it. Omit it to create a self-owned user. Use the `id` that `createTeam` (`POST /teams`) returns or `queryTeams` (`POST /teams/query`) lists.  A team that owns a user's lifecycle decides when the account ends: deactivating the team deactivates the user and ends their memberships in every team. A self-owned user survives the teams they belong to.  The team must be active. With `team_id` as well, both name the same team, or the request answers `400`: a user is created into one team. The owner is set here only and no operation changes it afterwards. */
  readonly lifecycleOwnerTeamId?: string;
}
