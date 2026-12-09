import type { GetResidencies200 } from "@zitadel/api/generated/model";

import { ApiService } from "@/lib/backend/api-service";
import { NotFoundError } from "@/lib/backend/errors";

/** The residencies a server offers, and whether a new project must name one. */
export type Residencies = Readonly<GetResidencies200>;

/** What a server that predates residencies offers: none, and none is required. */
const NONE: Residencies = { residencies: [], required: false };

/**
 * Where a server keeps a new project's data.
 *
 * @remarks
 * A person picks a data residency (`eu`, `us`), never a cell: Zitadel Cloud
 * places the project in one of the residency's cells. Zitadel Cloud requires a
 * residency; a self-hosted server offers none and keeps every project where it
 * runs. A server that does not know the operation offers none either.
 */
export class ResidencyService extends ApiService {
  /**
   * Read the residencies the server offers.
   *
   * @returns The residencies, and whether a create must name one.
   */
  async offered(): Promise<Residencies> {
    try {
      return await this.client.getResidencies();
    } catch (error) {
      if (error instanceof NotFoundError) {
        return NONE;
      }
      throw error;
    }
  }
}
