/**
 * Options for the search operation.
 */
export interface SearchOptions {
  /**
   * The project to search, by the `id` that `createProject` (`POST /projects`) returns. Omit it to search the credential's own project with a project secret, or the projects the person can act on with a session.
   * @example projectId: Example - proj_01KWH1P4MYS7F0N9WD3P2E4YM5
   */
  readonly projectId?: string;
}
