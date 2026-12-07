import { api } from "@/api/zitadel";
import { useAsync } from "@/hooks/use-async";

/** A residency a project can be created in: where its data is kept. */
export type Residency = Readonly<{ id: string; name: string }>;

/** What the server offers, and whether a new project must name one. */
export type Residencies = Readonly<{ residencies: readonly Residency[]; required: boolean }>;

/** A self-hosted server, or one that predates residencies: none, and none needed. */
const NONE: Residencies = { residencies: [], required: false };

/**
 * The residencies this console's server offers (`GET /residencies`). Zitadel
 * Cloud requires one, so the new-project command names it; a self-hosted
 * server offers none and the command stays as it was. `undefined` while
 * loading; a failed read offers none, so the command is never held back.
 */
export function useResidencies(): Residencies | undefined {
  return useAsync(readResidencies, NONE, []);
}

function readResidencies(): Promise<Residencies> {
  return api.getResidencies().then((answer) => ({
    residencies: answer.residencies.map(({ id, name }) => ({ id, name })),
    required: answer.required,
  }));
}

/**
 * The residency to preselect: the one nearest the browser by its time zone.
 * Only a default the person can change, never a choice made for them.
 */
export function nearestResidency(
  ids: readonly string[],
  timeZone: string = Intl.DateTimeFormat().resolvedOptions().timeZone ?? "",
): string | undefined {
  const region = timeZone.split("/")[0] ?? "";
  const wanted =
    region === "America" ? "us" : ["Asia", "Australia", "Pacific"].includes(region) ? "ap" : "eu";
  return ids.find((id) => id === wanted) ?? ids[0];
}
