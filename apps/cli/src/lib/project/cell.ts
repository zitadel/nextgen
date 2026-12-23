/** A project id that names its cell, `proj_<cell>_<ulid>`, as the server reads it. */
const CELL_PROJECT_ID = /^proj_([a-z][a-z0-9]{1,15})_[^_]+$/;

/**
 * The cell a project id names (ADR 103 §11).
 *
 * @param projectId - The project's id.
 * @returns The cell's id, or `undefined` for an id that names none, as one
 *   created before cells.
 */
export function cellOfProject(projectId: string): string | undefined {
  return CELL_PROJECT_ID.exec(projectId)?.[1];
}
