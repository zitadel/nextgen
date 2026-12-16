import type { ListCells200CellsItem } from "@zitadel/api/generated/model";

import { ApiService } from "@/lib/backend/api-service";

/** A cell, as the list returns one. */
export type PlatformCell = Readonly<ListCells200CellsItem>;

/**
 * The deployment's cells (ADR 102 §7): the servers that hold projects in one
 * jurisdiction each. Only a platform admin reads them.
 *
 * @remarks
 * Adding a cell answers a join token, so it takes a fresh console sign-in and
 * never a token, as making a platform admin does (ADR 098 §3): this service
 * only reads, since the CLI holds a token.
 */
export class PlatformCellService extends ApiService {
  /**
   * List the cells, oldest first.
   *
   * @returns Every cell.
   */
  async list(): Promise<readonly PlatformCell[]> {
    const listed = await this.client.listCells();
    return listed.cells;
  }
}
