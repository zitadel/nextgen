/**
 * Options for the getProjectClaimWindow operation.
 */
export interface GetProjectClaimWindowOptions {
  /**
   * The `challenge_id` that `createProjectClaim` (`POST /projects/{project_id}/claim/init`) returns for this claim. The claim URL carries it.
   * @example challengeId: Example - ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C
   */
  readonly challengeId: string;
}
