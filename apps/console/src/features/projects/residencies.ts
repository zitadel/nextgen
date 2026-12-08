import { api } from "@/api/zitadel";
import { useAsync } from "@/hooks/use-async";
import { sessionCached } from "@/lib/session-cache";

/** A residency a project can be created in: where its data is kept. */
export type Residency = Readonly<{ id: string; name: string }>;

/** What the server offers, and whether a new project must name one. */
export type Residencies = Readonly<{ residencies: readonly Residency[]; required: boolean }>;

/** A self-hosted server, or one that predates residencies: none, and none needed. */
const NONE: Residencies = { residencies: [], required: false };

/**
 * One read for every place that names a residency (the new-project command,
 * the Projects list, a project's header, the switcher): the answer is the
 * same for everyone and changes only when the operator adds a residency.
 */
const readResidencies = sessionCached(
  (): Promise<Residencies> =>
    api.getResidencies().then((answer) => ({
      residencies: answer.residencies.map(({ id, name }) => ({ id, name })),
      required: answer.required,
    })),
  5 * 60_000,
);

/**
 * The residencies this console's server offers (`GET /residencies`). Zitadel
 * Cloud requires one, so the new-project command names it; a self-hosted
 * server offers none and the command stays as it was. `undefined` while
 * loading; a failed read offers none, so the command is never held back.
 */
export function useResidencies(): Residencies | undefined {
  return useAsync(readResidencies, NONE, []);
}

/**
 * A residency as every screen names it: the server's name for it ("United
 * States", "Europe (EU + UK)"), so the list, a project's header and the
 * choice at creation read the same. Until the names are read, and for a
 * residency the server no longer offers, its id in capitals (`US`).
 */
export function residencyName(
  residency: string | undefined,
  offered: Residencies | undefined,
): string | undefined {
  if (!residency) return undefined;
  return offered?.residencies.find(({ id }) => id === residency)?.name ?? residency.toUpperCase();
}

/** {@link residencyName} for a component: reads the server's names once. */
export function useResidencyName(): (residency: string | undefined) => string | undefined {
  const offered = useResidencies();
  return (residency) => residencyName(residency, offered);
}
