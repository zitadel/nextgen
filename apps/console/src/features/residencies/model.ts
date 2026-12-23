/**
 * Residencies: the cells a project's data can be kept in (root ADR 103 §11).
 * Pure: no requests, no React.
 *
 * Whether the deployment has cells is read from `listResidencies` alone: it
 * lists the platform's active cells, and a server without cells (role `all`,
 * self-hosted) lists none. So an empty list is a deployment without cells,
 * where no residency is chosen, no region is shown and an unclaimed project
 * is never deleted. A failed read counts as empty: everything that depends on
 * it is decoration, never a gate.
 */

/** A cell a project can be created in, as `listResidencies` lists it. */
export interface Residency {
  /** The cell's id, such as `eu1`: what `--residency` and a project id name. */
  id: string;
  /** Where the cell keeps its projects' data, such as `eu` or `us`. */
  jurisdiction: string;
  /** The platform's built-in cell: where a project goes when its team names no default. */
  default: boolean;
}

/** Whether the deployment has cells: the platform lists at least one. */
export function hasCells(residencies: readonly Residency[]): boolean {
  return residencies.length > 0;
}

/** The shape of a cell id, as the server checks it (`domain.ValidCellID`). */
const CELL_ID = /^[a-z][a-z0-9]{1,15}$/;

/**
 * The cell a project id names, `proj_<cell>_<ulid>` (`domain.ProjectCell`):
 * a project's region. `undefined` for an id that names none, as the platform
 * project's `proj_platform`.
 */
export function cellOfProject(projectId: string): string | undefined {
  if (!projectId.startsWith("proj_")) return undefined;
  const parts = projectId.slice("proj_".length).split("_");
  if (parts.length !== 2) return undefined;
  const [cell, body] = parts;
  return cell && body && CELL_ID.test(cell) ? cell : undefined;
}

/**
 * A cell as a person reads it: its id, then its jurisdiction when the
 * platform lists the cell (`us1 (US)`).
 */
export function cellLabel(cell: string, residencies: readonly Residency[]): string {
  const jurisdiction = residencies.find((residency) => residency.id === cell)?.jurisdiction;
  return jurisdiction ? `${cell} (${jurisdiction.toUpperCase()})` : cell;
}

/**
 * A project's region for its header: the cell its id names, labelled. Only
 * in a deployment with cells: elsewhere every project is where the server
 * runs, and the id's cell (`local`) says nothing.
 */
export function projectRegion(
  projectId: string,
  residencies: readonly Residency[],
): string | undefined {
  if (!hasCells(residencies)) return undefined;
  const cell = cellOfProject(projectId);
  return cell ? cellLabel(cell, residencies) : undefined;
}

/**
 * The region the platform itself runs in, labelled: that of its built-in
 * cell, which is the default one and shares the platform's database. A
 * project's name, access and administrators are kept there whatever the
 * project's own region is (root ADR 103 §4). `undefined` when the platform
 * lists no built-in cell.
 */
export function platformRegion(residencies: readonly Residency[]): string | undefined {
  const builtIn = residencies.find((residency) => residency.default);
  return builtIn && cellLabel(builtIn.id, residencies);
}

/**
 * The residency a new project starts with: the team's default when the
 * platform still lists it, else the cell marked as the default, else the
 * first. `undefined` without cells.
 */
export function initialResidency(
  residencies: readonly Residency[],
  teamDefault?: string,
): string | undefined {
  if (teamDefault && residencies.some((residency) => residency.id === teamDefault)) {
    return teamDefault;
  }
  return (residencies.find((residency) => residency.default) ?? residencies[0])?.id;
}
