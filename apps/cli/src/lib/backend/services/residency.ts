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

/**
 * The residency to preselect: the one nearest this machine by its time zone.
 * Only a default for a question the person answers, never a choice made for
 * them, so it needs no address lookup.
 *
 * @param ids - The residencies offered.
 * @param timeZone - The machine's IANA time zone.
 * @returns The id to preselect, or undefined when none is offered.
 */
export function nearestResidency(
  ids: readonly string[],
  timeZone: string = Intl.DateTimeFormat().resolvedOptions().timeZone ?? "",
): string | undefined {
  const region = timeZone.split("/")[0] ?? "";
  const wanted =
    region === "America" ? "us" : ["Asia", "Australia", "Pacific"].includes(region) ? "ap" : "eu";
  return (
    ids.find((id) => {
      return id === wanted;
    }) ?? ids[0]
  );
}
