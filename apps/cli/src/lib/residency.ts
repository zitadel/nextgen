import { ResidencyService, type ZitadelClient } from "@/lib/backend";
import { ZitadelError } from "@/lib/errors";
import { escapeControlCharacters } from "@/lib/terminal-text";
import type { Questions } from "@/lib/ui/questions";

/** The page that says what a residency covers, and that platform data is not part of it. */
const RESIDENCY_DOCS = "https://preview.zitadel.com/docs/concepts/data-residency";

/**
 * What choosing a project's residency takes.
 */
export type ResidencyChoice = Readonly<{
  /** The client of the server the project is created on. */
  client: ZitadelClient;
  /** What `--residency` named. */
  flag: string | undefined;
  /** The server, for what a refusal says. */
  server: string;
  /** Who to ask, or undefined when nobody can be asked. */
  ask: Questions | undefined;
  /** How a refusal tells the person to try again, such as "Run setup again". */
  retry: string;
}>;

/**
 * The data residency a new project is created in.
 *
 * @remarks
 * Zitadel Cloud asks for one (`eu`, `us`) and places the project in one of
 * its cells; a self-hosted or local server offers none and keeps the project
 * where it runs, so nothing is asked. `--residency` answers the question;
 * without it a person is asked, with nothing preselected: where a project's
 * data is kept is a legal choice that cannot be changed later, so it is never
 * defaulted from the machine's time zone, which says where the machine is, not
 * where the data must live. A run with nobody to ask is refused with the
 * values to pass, never guessed.
 *
 * @param choice - The server, the flag and who to ask.
 * @returns The residency to create the project in, or undefined for none.
 * @throws {@link ZitadelError} When a residency is needed and nobody can be asked, or one is
 *   named that the server does not offer.
 */
export async function chooseResidency(choice: ResidencyChoice): Promise<string | undefined> {
  const { client, flag, server, ask, retry } = choice;
  const offered = await new ResidencyService(client).offered();
  const ids = offered.residencies.map((residency) => {
    return residency.id;
  });
  const where = escapeControlCharacters(server);
  if (flag !== undefined) {
    if (ids.includes(flag)) {
      return flag;
    }
    throw new ZitadelError(
      "E_VALIDATION",
      ids.length === 0
        ? `${where} keeps every project where it runs and takes no --residency`
        : `${where} offers no residency ${escapeControlCharacters(flag)}`,
      {
        hint:
          ids.length === 0
            ? `${retry} without --residency.`
            : `${retry} with --residency set to one of: ${ids.join(", ")}.`,
        details: { residencies: ids, server },
      },
    );
  }
  if (!offered.required) {
    return undefined;
  }
  if (ask === undefined) {
    throw new ZitadelError(
      "E_VALIDATION",
      `${where} needs to know where to keep the project's data`,
      {
        hint: `${retry} with --residency set to one of: ${ids.join(", ")}. It cannot be changed later; ${RESIDENCY_DOCS} says what each covers.`,
        details: { residencies: ids, server },
      },
    );
  }
  return ask.select({
    name: "residency",
    message: `Where should the project's data be kept? It cannot be changed later (${RESIDENCY_DOCS}).`,
    options: offered.residencies.map((residency) => {
      return { value: residency.id, label: `${residency.name} (${residency.id})` };
    }),
  });
}
