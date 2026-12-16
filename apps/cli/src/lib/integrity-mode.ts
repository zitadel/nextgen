/**
 * How a project keeps its sign-in configuration consistent, as the server
 * reports it on the project. In a mode other than `off` the project has
 * nothing to release or deploy, so the commands that do are replaced.
 */
type IntegrityMode = "off" | "validate_on_save" | "pinned_logins";

/** The command ids a mode other than `off` replaces, plural aliases included. */
const REPLACED = /^(deploy|releases?|deployments?)(:|$)/;

/** What to run in each mode instead of a replaced command. */
const INSTEAD: Readonly<Record<Exclude<IntegrityMode, "off">, string>> = {
  validate_on_save: "zitadel apply",
  pinned_logins: "zitadel logins update",
};

/**
 * Whether a project in `mode` replaces the command `id`.
 *
 * @param mode - The project's mode, undefined when the server reports none.
 * @param id - The command's id, as oclif knows it.
 * @returns Whether the command is replaced.
 */
export function replacedIn(mode: string | undefined, id: string): mode is keyof typeof INSTEAD {
  return mode !== undefined && mode in INSTEAD && REPLACED.test(id);
}

/**
 * The command a project in `mode` runs instead of a replaced one.
 *
 * @param mode - The project's mode.
 * @returns The command line.
 */
export function insteadIn(mode: keyof typeof INSTEAD): string {
  return INSTEAD[mode];
}

/**
 * Whether `id` shows a list of commands, which leaves the replaced ones out.
 *
 * @param id - The command's id, undefined for the root help.
 * @returns Whether it lists commands.
 */
export function listsCommands(id: string | undefined): boolean {
  return id === undefined || id === "help" || id === "commands" || id === "--help" || id === "-h";
}
