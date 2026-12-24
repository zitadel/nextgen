import { api } from "@/api/zitadel";
import { sessionCached } from "@/lib/session-cache";

import type { Residency } from "./model";

/**
 * `listResidencies`, shared by its callers for a few minutes: the cells a
 * deployment has change when an operator adds one, not between two screens.
 */
const listResidenciesCached = sessionCached(
  async (): Promise<Residency[]> => (await api.listResidencies()).residencies,
  5 * 60_000,
);

/**
 * The cells a project can be created in, or none on a deployment without
 * cells. Public, so the claim page reads it before anyone signs in. A failed
 * read answers none: a region, a residency picker and the deletion notice are
 * decoration, and a screen never fails for them (`model.ts`).
 */
export async function fetchResidencies(): Promise<Residency[]> {
  try {
    return await listResidenciesCached();
  } catch {
    return [];
  }
}
