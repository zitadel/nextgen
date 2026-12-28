/**
 * Options for the publishPlatformSchema operation.
 */
export interface PublishPlatformSchemaOptions {
  /**
   * The team ID: the `id` that `createTeam` (`POST /teams`) or `queryTeams` (`POST /teams/query`) returns.
   * @example teamId: Example - team_01KZZY8PX8K8ATNVDSMRCZY4N1
   */
  readonly teamId?: string;
}
